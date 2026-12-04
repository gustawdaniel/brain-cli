// brain — Unified CLI Control Center for Brain OS & Infrastructure
//
// Replaces previous Python bin/brain and Go infra/brainctl with a single
// zero-dependency static binary.
package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

const usage = `brain — Unified Control Center for Brain OS & Infrastructure

Użycie:
  brain <polecenie> [argumenty]

Główne polecenia użytkownika:
  tasks, t       [filtr] [--tag T]     Decyzje, odbiór wyników AI, kolejka (--all: całość)
  inbox, in      [tekst...]            Szybki wrzut myśli do GTD lub przegląd skrzynki
  session, s     [id_lub_slug]         Start sesji roboczej (kopiuje prompt, otwiera Claude/Aider/Pi)
  done, d        <id_lub_slug> [notka] Oznaczenie zadania lub projektu jako zakończone
  projects, p    [filtr]               Spis aktywnych projektów, repozytoriów i notatek
  status, st                           Diagnostyka usług lokalnych i zdalnego silnika GTD
  doctor                               Kompleksowa diagnostyka systemu, portów i sieci
  secrets, sec   [status|get|set|ensure] Sekrety instalacji (na hoście lokalnie, ze stacji przez SSH)
  support        [wiadomość|chat|login|logout] Interaktywny terminal wsparcia Hyperself (support.hyperself.dev)
  journal, j     [gen|view|raw|copy] [dat] Autonomiczny dziennik dnia i telemetria pracy
  docs           [--private|-p]        Otwórz dokumentację klienta VitePress (lub prywatną)
  ops                                  Otwórz prywatny portal Brain Ops VitePress (roadmapa, flota)
  network, net                         Historia stron WWW i telemetria sieciowa
  upgrade                              Aktualizacja systemu — jeszcze niezaimplementowana (plan: Roadmap 5.9)

Zarządzanie infrastrukturą (zastępuje dawny brainctl):
  render <site>                        Generuje build/<site>/ (pliki instancji i sieci)
  ssh-config <site>                    Wyświetla konfigurację ~/.ssh/config dla instancji
  ssh-install <site>                   Instaluje konfigurację SSH w ~/.ssh/brain/<site>.conf
  infra <render|ssh-config|ssh-install> <site>
`

func main() {
	initConfig()

	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(0)
	}

	cmd := strings.ToLower(os.Args[1])
	args := os.Args[2:]

	switch cmd {
	case "tasks", "t":
		showAll := false
		tag := ""
		var filterParts []string
		for i := 0; i < len(args); i++ {
			a := args[i]
			if a == "--all" || a == "-a" {
				showAll = true
			} else if (a == "--tag" || a == "-t") && i+1 < len(args) {
				tag = args[i+1]
				i++
			} else if strings.HasPrefix(a, "--tag=") {
				tag = strings.TrimPrefix(a, "--tag=")
			} else if !strings.HasPrefix(a, "-") {
				filterParts = append(filterParts, a)
			}
		}
		if err := runTasks(strings.Join(filterParts, " "), tag, showAll); err != nil {
			os.Exit(1)
		}

	case "inbox", "in":
		limit := 15
		var textArgs []string
		for i := 0; i < len(args); i++ {
			if args[i] == "--limit" && i+1 < len(args) {
				limit, _ = strconv.Atoi(args[i+1])
				i++
			} else {
				textArgs = append(textArgs, args[i])
			}
		}
		if err := runInbox(textArgs, limit); err != nil {
			os.Exit(1)
		}

	case "session", "s":
		slug := ""
		if len(args) > 0 {
			slug = args[0]
		}
		if err := runSession(slug); err != nil {
			os.Exit(1)
		}

	case "done", "d":
		if len(args) == 0 {
			fmt.Println("Użycie: brain done <id_lub_slug> [notatka]")
			os.Exit(1)
		}
		target := args[0]
		note := strings.Join(args[1:], " ")
		if err := runDone(target, note); err != nil {
			os.Exit(1)
		}

	case "projects", "p":
		filter := ""
		if len(args) > 0 {
			filter = strings.Join(args, " ")
		}
		if err := runProjects(filter); err != nil {
			os.Exit(1)
		}

	case "status", "st":
		if err := runStatus(); err != nil {
			os.Exit(1)
		}

	case "doctor":
		if err := runDoctor(); err != nil {
			os.Exit(1)
		}

	case "secrets", "sec":
		action := "status"
		key := ""
		if len(args) > 0 {
			action = args[0]
		}
		if len(args) > 1 {
			key = args[1]
		}
		if err := runSecrets(action, key); err != nil {
			fmt.Fprintf(os.Stderr, "brain secrets: %v\n", err)
			os.Exit(1)
		}

	case "support":
		if err := runSupport(args); err != nil {
			fmt.Fprintf(os.Stderr, "brain support: %v\n", err)
			os.Exit(1)
		}

	case "journal", "j":
		if err := runJournal(args); err != nil {
			os.Exit(1)
		}

	case "docs":
		isPrivate := false
		for _, a := range args {
			if a == "--private" || a == "-p" {
				isPrivate = true
			}
		}
		if err := runDocs(isPrivate); err != nil {
			os.Exit(1)
		}

	case "ops", "doc":
		if err := runDocs(true); err != nil {
			os.Exit(1)
		}

	case "network", "net":
		action := "open"
		query := ""
		if len(args) > 0 {
			action = args[0]
		}
		if len(args) > 1 {
			query = args[1]
		}
		if err := runNetwork(action, query); err != nil {
			os.Exit(1)
		}

	case "upgrade":
		checkOnly := false
		for _, a := range args {
			if a == "--check" || a == "-c" {
				checkOnly = true
			}
		}
		if err := runUpgrade(checkOnly, ""); err != nil {
			os.Exit(1)
		}

	// Infrastructure commands (replacing brainctl)
	case "render":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "użycie: brain render <site>")
			os.Exit(2)
		}
		handleRender(args[0])

	case "ssh-config":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "użycie: brain ssh-config <site>")
			os.Exit(2)
		}
		handleSSHConfig(args[0])

	case "ssh-install":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "użycie: brain ssh-install <site>")
			os.Exit(2)
		}
		handleSSHInstall(args[0])

	case "infra":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "użycie: brain infra <render|ssh-config|ssh-install> <site>")
			os.Exit(2)
		}
		switch args[0] {
		case "render":
			handleRender(args[1])
		case "ssh-config":
			handleSSHConfig(args[1])
		case "ssh-install":
			handleSSHInstall(args[1])
		default:
			fmt.Fprintln(os.Stderr, "nieznana podkomenda infra:", args[0])
			os.Exit(2)
		}

	case "version", "-v", "--version":
		fmt.Printf("brain %s (%s/%s)\n", CurrentVersion, runtime.GOOS, runtime.GOARCH)

	case "help", "-h", "--help":
		fmt.Print(usage)

	default:
		knownCmds := []string{
			"tasks", "inbox", "session", "done", "projects", "status", "doctor",
			"secrets", "support", "journal", "docs", "network", "upgrade",
			"render", "ssh-config", "ssh-install", "version",
		}
		suggestion := ""
		for _, k := range knownCmds {
			if strings.HasPrefix(k, cmd) || strings.HasPrefix(cmd, k) {
				suggestion = k
				break
			}
		}
		fmt.Fprintf(os.Stderr, "brain: nieznane polecenie %q\n", cmd)
		if suggestion != "" {
			fmt.Fprintf(os.Stderr, "  Czy chodziło o: %s%sbrain %s%s?\n", CBold, CCyan, suggestion, CReset)
		}
		fmt.Fprintln(os.Stderr, "\nUżyj 'brain --help' aby wyświetlić listę dostępnych poleceń.")
		os.Exit(1)
	}
}

func handleRender(siteName string) {
	site, err := loadSite(cfg.RepoRoot, siteName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "brain render:", err)
		os.Exit(1)
	}
	out, err := renderSite(cfg.RepoRoot, site)
	if err != nil {
		fmt.Fprintln(os.Stderr, "brain render:", err)
		os.Exit(1)
	}
	fmt.Println(out)
}

func handleSSHConfig(siteName string) {
	site, err := loadSite(cfg.RepoRoot, siteName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "brain ssh-config:", err)
		os.Exit(1)
	}
	fmt.Print(sshConfig(site))
}

func handleSSHInstall(siteName string) {
	site, err := loadSite(cfg.RepoRoot, siteName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "brain ssh-install:", err)
		os.Exit(1)
	}
	path, err := sshInstall(site)
	if err != nil {
		fmt.Fprintln(os.Stderr, "brain ssh-install:", err)
		os.Exit(1)
	}
	fmt.Println(path)
}
