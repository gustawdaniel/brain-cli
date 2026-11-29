package main

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
)

// Sekrety instalacji Brain OS żyją tylko na jej hoście, jeden plik na klucz
// (0600) w ~/.config/brain/secrets albo /etc/brain/secrets. Ten sam `brain
// secrets` działa na hoście (bezpośrednio na katalogu) i na stacji roboczej
// (przez SSH na BRAIN_HOST, gdzie uruchamia `brain secrets` lokalnie).
//
//	brain secrets set <klucz>      wartość z ukrytego promptu albo ze stdin
//	brain secrets ensure <klucz>   losowa wartość, jeśli klucza brak
//	brain secrets get <klucz>      wypisuje wartość (dla skryptów provisioningu)
//	brain secrets status           klucze z datą zmiany, nigdy wartości
//	brain secrets rm <klucz>       usuwa klucz

var secretKeyRe = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)*$`)

// localSecretsDir zwraca katalog sekretów, gdy działamy na hoście instalacji.
// Pusty wynik = stacja robocza, sekrety są gdzie indziej (SSH).
func localSecretsDir() string {
	if d := os.Getenv("BRAIN_SECRETS_DIR"); d != "" {
		return d
	}
	var candidates []string
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".config", "brain", "secrets"))
	}
	candidates = append(candidates, "/etc/brain/secrets")
	for _, d := range candidates {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	return ""
}

func runSecrets(action, key string) error {
	if action == "" {
		action = "status"
	}
	dir := localSecretsDir()
	if dir == "" {
		return runSecretsRemote(action, key)
	}
	// Katalog należy do właściciela hosta (0700). Inny użytkownik bez dostępu
	// dostaje automatyczne sudo, żeby nikt nie musiał pamiętać, kiedy go użyć.
	if f, err := os.Open(dir); err != nil {
		if os.Geteuid() != 0 {
			return reexecWithSudo()
		}
		return err
	} else {
		f.Close()
	}
	return runSecretsLocal(dir, action, key, os.Stdin, os.Stdout)
}

func runSecretsLocal(dir, action, key string, in io.Reader, out io.Writer) error {
	needKey := map[string]bool{"set": true, "ensure": true, "get": true, "rm": true}
	if needKey[action] && !secretKeyRe.MatchString(key) {
		return fmt.Errorf("niepoprawny klucz %q (małe litery, cyfry, _, kropki: np. tavily.api_key)", key)
	}
	path := filepath.Join(dir, key)
	switch action {
	case "set":
		value, err := readSecretValue(key, in)
		if err != nil {
			return err
		}
		if value == "" {
			return fmt.Errorf("pusta wartość, nic nie zapisano")
		}
		if err := writeSecretFile(dir, path, []byte(value)); err != nil {
			return err
		}
		fmt.Fprintf(out, "zapisano %s\n", key)
		return applySecrets(out)
	case "ensure":
		if st, err := os.Stat(path); err == nil && st.Size() > 0 {
			fmt.Fprintf(out, "%s już jest, bez zmian\n", key)
			return nil
		}
		buf := make([]byte, 48)
		if _, err := rand.Read(buf); err != nil {
			return err
		}
		v := strings.NewReplacer("/", "", "+", "", "=", "").Replace(base64.StdEncoding.EncodeToString(buf))
		if len(v) > 40 {
			v = v[:40]
		}
		if err := writeSecretFile(dir, path, []byte(v)); err != nil {
			return err
		}
		fmt.Fprintf(out, "wygenerowano %s\n", key)
	case "get":
		b, err := os.ReadFile(path)
		if errors.Is(err, os.ErrPermission) && os.Geteuid() != 0 {
			// Plik należy do innego użytkownika (np. utworzył go root) — nie udawaj,
			// że klucza nie ma: wtedy provisioning wpisałby pustą wartość.
			return reexecWithSudo()
		}
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("brak dostępu do %s: %v", path, err)
		}
		if err != nil || len(b) == 0 {
			return fmt.Errorf("brak sekretu %s (brain secrets set %s)", key, key)
		}
		_, err = out.Write(b)
		return err
	case "rm":
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("brak sekretu %s", key)
		}
		fmt.Fprintf(out, "usunięto %s\n", key)
		return applySecrets(out)
	case "status":
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			if st, err := os.Stat(filepath.Join(dir, n)); err == nil {
				fmt.Fprintf(out, "%s  %s\n", st.ModTime().Format("2006-01-02 15:04"), n)
			}
		}
	default:
		return fmt.Errorf("nieznana akcja %q — użyj: set | ensure | get | status | rm", action)
	}
	return nil
}

// writeSecretFile zapisuje klucz (0600) z właścicielem katalogu sekretów, także
// gdy pisze root (provisioning, sudo). Inaczej właściciel hosta widzi klucz w
// `status`, ale nie może go odczytać.
func writeSecretFile(dir, path string, value []byte) error {
	if err := os.WriteFile(path, value, 0o600); err != nil {
		return err
	}
	if os.Geteuid() == 0 {
		if st, err := os.Stat(dir); err == nil {
			if sys, ok := st.Sys().(*syscall.Stat_t); ok {
				return os.Chown(path, int(sys.Uid), int(sys.Gid))
			}
		}
	}
	return nil
}

// applySecrets przenosi zmianę klucza do działających aplikacji: uruchamia
// provisioning instancji apps w trybie BRAIN_CONFIG_ONLY (wpisuje klucze do .env
// i restartuje tylko usługi, którym zmienił się .env; bez pobierania obrazów). Bez tego `set` zapisywał klucz,
// a /setup i usługi dalej pokazywały „Brak” aż do ręcznego provisioningu.
// Skrypty provisioningu wołają tylko get/ensure/status, więc nie ma pętli.
func applySecrets(out io.Writer) error {
	script := os.Getenv("BRAIN_APPS_PROVISION")
	if script == "" {
		if home, err := os.UserHomeDir(); err == nil {
			script = filepath.Join(home, "brain", "apps", "provision.sh")
		}
		if _, err := os.Stat(script); err != nil {
			for _, candidate := range []string{
				"/root/brain/apps/provision.sh",
				"/home/debian/brain/apps/provision.sh",
				"/home/ubuntu/brain/apps/provision.sh",
			} {
				if _, err := os.Stat(candidate); err == nil {
					script = candidate
					break
				}
			}
		}
	}
	if _, err := os.Stat(script); err != nil {
		fmt.Fprintf(out, "uwaga: brak %s — klucz zadziała po najbliższym provisioningu apps\n", script)
		return nil
	}
	fmt.Fprintln(out, "stosuję w aplikacjach (provisioning apps)...")
	cmd := exec.Command("bash", script)
	cmd.Dir = filepath.Dir(script)
	// Tylko konfiguracja: bez pobierania nowych obrazów, restart wyłącznie usług ze zmienionym .env.
	cmd.Env = append(os.Environ(), "BRAIN_CONFIG_ONLY=1")
	logs, err := cmd.CombinedOutput()
	if err != nil {
		lines := strings.Split(strings.TrimSpace(string(logs)), "\n")
		if len(lines) > 15 {
			lines = lines[len(lines)-15:]
		}
		return fmt.Errorf("provisioning apps nie powiódł się: %v\n%s", err, strings.Join(lines, "\n"))
	}
	fmt.Fprintln(out, "gotowe: aplikacje mają aktualne klucze")
	return nil
}

// readSecretValue czyta wartość z ukrytego promptu (terminal) albo ze stdin
// (np. `brain secrets set google.calendar_credentials < plik.json`).
func readSecretValue(key string, in io.Reader) (string, error) {
	if f, ok := in.(*os.File); ok && isTerminal(f) {
		fmt.Fprintf(os.Stderr, "%s: ", key)
		echo := exec.Command("stty", "-echo")
		echo.Stdin = f
		_ = echo.Run()
		line, err := bufio.NewReader(f).ReadString('\n')
		restore := exec.Command("stty", "echo")
		restore.Stdin = f
		_ = restore.Run()
		fmt.Fprintln(os.Stderr)
		if err != nil && err != io.EOF {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	b, err := io.ReadAll(in)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(b), "\r\n"), nil
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func reexecWithSudo() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	sudo, err := exec.LookPath("sudo")
	if err != nil {
		return fmt.Errorf("brak dostępu do katalogu sekretów i brak sudo")
	}
	return syscall.Exec(sudo, append([]string{"sudo", self}, os.Args[1:]...), os.Environ())
}

// runSecretsRemote uruchamia `brain secrets` na hoście instalacji przez SSH,
// Twoim kluczem (bez sudo na stacji roboczej: sudo użyłby kluczy roota).
func runSecretsRemote(action, key string) error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("uruchom bez sudo: brain secrets %s %s (sudo na stacji roboczej używa kluczy SSH roota)", action, key)
	}
	host := cfg.BrainHost
	args := []string{}
	// -t tylko przy interaktywnym użyciu (ukryty prompt); w skryptach i potokach bez.
	if isTerminal(os.Stdin) && isTerminal(os.Stdout) {
		args = append(args, "-t")
	}
	args = append(args, host, "brain", "secrets", action)
	if key != "" {
		args = append(args, key)
	}
	cmd := exec.Command("ssh", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() != 255 {
		// Błąd zgłosił już `brain secrets` na hoście (np. brak klucza) — tylko kod wyjścia.
		os.Exit(exitErr.ExitCode())
	}
	if err != nil {
		return fmt.Errorf("brak połączenia z %s (%v) — sprawdź `tailscale status`, dostęp SSH i czy jest tam `brain` (instaluje go host-setup.sh)", host, err)
	}
	return nil
}

func runSupport(subcmd string, hours int) error {
	if subcmd != "grant" && subcmd != "revoke" {
		fmt.Printf("Użycie: brain support grant [--hours 2] | brain support revoke\n")
		return nil
	}
	// Sesje serwisowe (grant/revoke + rejestr) to ClickUp 5.8a/5.8b — jeszcze nie ma.
	fmt.Printf("%sbrain support %s: jeszcze niezaimplementowane (roadmapa 5.8b).%s\n", CYellow, subcmd, CReset)
	return nil
}
