package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type SupportUser struct {
	Email string `json:"email"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

type SupportSession struct {
	Token     string      `json:"token"`
	User      SupportUser `json:"user"`
	ExpiresAt string      `json:"expires_at,omitempty"`
}

type ChatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatPayload struct {
	ChatID   string    `json:"chatId"`
	Messages []ChatMsg `json:"messages"`
	Stream   bool      `json:"stream"`
}

func getSupportBaseURL() string {
	if u := os.Getenv("SUPPORT_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	if u := os.Getenv("HYPERSELF_SUPPORT_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return "https://support.hyperself.dev"
}

func getSupportSessionPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".config", "brain", "support_session.json")
}

func loadSupportSession() (*SupportSession, error) {
	// 1. Direct env token override
	if token := os.Getenv("SUPPORT_TOKEN"); token != "" {
		return &SupportSession{
			Token: token,
			User: SupportUser{
				Email: "operator@hyperself.dev",
				Name:  "Hyperself Operator (ENV)",
				Role:  "admin",
			},
		}, nil
	}
	if token := os.Getenv("SUPPORT_ADMIN_TOKEN"); token != "" {
		return &SupportSession{
			Token: token,
			User: SupportUser{
				Email: "admin@hyperself.dev",
				Name:  "Admin API (ENV)",
				Role:  "admin",
			},
		}, nil
	}

	p := getSupportSessionPath()
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}

	var sess SupportSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, err
	}
	if sess.Token == "" {
		return nil, fmt.Errorf("pusty token w sesji")
	}
	return &sess, nil
}

func saveSupportSession(sess *SupportSession) error {
	p := getSupportSessionPath()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0600)
}

func checkSessionValid(sess *SupportSession) bool {
	if sess == nil || sess.Token == "" {
		return false
	}
	req, err := http.NewRequest("GET", getSupportBaseURL()+"/api/auth/me", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+sess.Token)
	req.Header.Set("User-Agent", "Brain-CLI/1.0")

	client := &http.Client{Timeout: 6 * time.Second}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return false
	}
	defer resp.Body.Close()

	var res struct {
		Authenticated bool        `json:"authenticated"`
		User          SupportUser `json:"user"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err == nil && res.Authenticated {
		if res.User.Email != "" {
			sess.User = res.User
		}
		return true
	}
	return false
}

func interactiveLogin(reader *bufio.Reader) (*SupportSession, error) {
	fmt.Printf("\n%s%s🔑 LOGOWANIE DO PORTALU WSPARCIA HYPERSELF%s\n", CBold, CCyan, CReset)
	fmt.Printf("%sWprowadź adres e-mail zarejestrowany w Twojej instalacji Brain OS.%s\n\n", CDim, CReset)

	fmt.Printf("%sAdres e-mail: %s", CBold, CReset)
	email, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	email = strings.TrimSpace(email)
	if email == "" || !strings.Contains(email, "@") {
		return nil, fmt.Errorf("nieprawidłowy adres e-mail")
	}

	baseURL := getSupportBaseURL()

	// 1. Request PIN
	reqBody, _ := json.Marshal(map[string]string{"email": email})
	req, err := http.NewRequest("POST", baseURL+"/api/auth/request-pin", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Brain-CLI/1.0")

	fmt.Printf("%sWysyłanie żądania kodu PIN...%s\n", CDim, CReset)
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("błąd połączenia z %s: %w", baseURL, err)
	}
	defer resp.Body.Close()

	var reqRes struct {
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
		Message  string `json:"message"`
		Contacts struct {
			Calendar string `json:"calendar"`
			Email    string `json:"email"`
			Phone    string `json:"phone"`
		} `json:"contacts"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&reqRes)

	if resp.StatusCode == 403 && reqRes.Error == "NOT_REGISTERED" {
		fmt.Printf("\n%s❌ Adres %s nie figuruje w rejestrze klientów Brain OS.%s\n", CRed, email, CReset)
		fmt.Printf("%sSkontaktuj się z administratorem, aby uzyskać dostęp:%s\n", CYellow, CReset)
		fmt.Printf("  • Kalendarz: %s\n", reqRes.Contacts.Calendar)
		fmt.Printf("  • E-mail:    %s\n", reqRes.Contacts.Email)
		fmt.Printf("  • Telefon:   %s\n\n", reqRes.Contacts.Phone)
		return nil, fmt.Errorf("brak rejestracji konta")
	}

	if resp.StatusCode != 200 || !reqRes.OK {
		errMsg := reqRes.Message
		if errMsg == "" {
			errMsg = reqRes.Error
		}
		if errMsg == "" {
			errMsg = fmt.Sprintf("status %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("błąd serwera: %s", errMsg)
	}

	fmt.Printf("%s✓ Kod weryfikacyjny PIN został wysłany na Twój adres e-mail.%s\n", CGreen, CReset)
	fmt.Printf("%sWprowadź 6-cyfrowy kod PIN: %s", CBold, CReset)

	pin, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	pin = strings.TrimSpace(pin)
	if pin == "" {
		return nil, fmt.Errorf("pusty kod PIN")
	}

	// 2. Verify PIN
	verifyBody, _ := json.Marshal(map[string]string{"email": email, "pin": pin})
	vreq, err := http.NewRequest("POST", baseURL+"/api/auth/verify-pin", bytes.NewReader(verifyBody))
	if err != nil {
		return nil, err
	}
	vreq.Header.Set("Content-Type", "application/json")
	vreq.Header.Set("User-Agent", "Brain-CLI/1.0")

	vresp, err := client.Do(vreq)
	if err != nil {
		return nil, fmt.Errorf("błąd weryfikacji PIN: %w", err)
	}
	defer vresp.Body.Close()

	var vres struct {
		OK    bool        `json:"ok"`
		Token string      `json:"token"`
		Error string      `json:"error"`
		User  SupportUser `json:"user"`
	}
	_ = json.NewDecoder(vresp.Body).Decode(&vres)

	if vresp.StatusCode != 200 || !vres.OK || vres.Token == "" {
		errText := vres.Error
		if errText == "" {
			errText = "Nieprawidłowy lub wygasły kod PIN."
		}
		return nil, fmt.Errorf("%s", errText)
	}

	sess := &SupportSession{
		Token: vres.Token,
		User:  vres.User,
	}
	if err := saveSupportSession(sess); err != nil {
		fmt.Printf("%s⚠️  Nie udało się zapisać sesji lokalnie: %v%s\n", CYellow, err, CReset)
	}
	fmt.Printf("%s✓ Uwierzytelniono pomyślnie! Zalogowano jako: %s (%s)%s\n\n", CGreen, sess.User.Name, sess.User.Email, CReset)
	return sess, nil
}

func ensureSession(reader *bufio.Reader) (*SupportSession, error) {
	sess, err := loadSupportSession()
	if err == nil && checkSessionValid(sess) {
		return sess, nil
	}
	return interactiveLogin(reader)
}

func sendChatStream(sess *SupportSession, chatID string, convo []ChatMsg) (string, error) {
	baseURL := getSupportBaseURL()
	payload := ChatPayload{
		ChatID:   chatID,
		Messages: convo,
		Stream:   true,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", baseURL+"/api/chat", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+sess.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Brain-CLI/1.0")

	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("błąd transmisji do supportu: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 401 {
		return "", fmt.Errorf("SESJA_WYGASLA: Wymagane ponowne logowanie")
	}
	if resp.StatusCode != 200 {
		respBytes, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("serwer zwrócił błąd HTTP %d: %s", resp.StatusCode, string(respBytes))
	}

	reader := bufio.NewReader(resp.Body)
	var fullReply strings.Builder
	var currentEvent string

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return fullReply.String(), err
		}

		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			currentEvent = ""
			continue
		}

		if strings.HasPrefix(line, "event:") {
			currentEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}

		if strings.HasPrefix(line, "data:") {
			dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))

			switch currentEvent {
			case "token":
				var tok struct {
					Text string `json:"text"`
				}
				if err := json.Unmarshal([]byte(dataStr), &tok); err == nil && tok.Text != "" {
					fmt.Print(tok.Text)
					fullReply.WriteString(tok.Text)
				}
			case "tool_start":
				var tstart struct {
					Tool       string `json:"tool"`
					Name       string `json:"name"`
					Query      string `json:"query"`
					Title      string `json:"title"`
					SessionRef string `json:"sessionRef"`
				}
				_ = json.Unmarshal([]byte(dataStr), &tstart)
				label := tstart.Name
				if label == "" {
					label = tstart.Tool
				}
				detail := tstart.Title
				if detail == "" {
					detail = tstart.Query
				}
				if detail == "" {
					detail = tstart.SessionRef
				}
				if detail != "" {
					fmt.Printf("\n%s[⚙ %s: %s]%s\n", CYellow, label, detail, CReset)
				} else {
					fmt.Printf("\n%s[⚙ %s...]%s\n", CYellow, label, CReset)
				}
			case "tool_done":
				var tdone struct {
					Tool    string `json:"tool"`
					Summary string `json:"summary"`
				}
				_ = json.Unmarshal([]byte(dataStr), &tdone)
				if tdone.Summary != "" {
					fmt.Printf("%s[✓ %s]%s\n\n", CGreen, tdone.Summary, CReset)
				}
			case "done":
				var doneRes struct {
					Reply string `json:"reply"`
				}
				_ = json.Unmarshal([]byte(dataStr), &doneRes)
				if fullReply.Len() == 0 && doneRes.Reply != "" {
					fmt.Print(doneRes.Reply)
					fullReply.WriteString(doneRes.Reply)
				}
				fmt.Println()
				return fullReply.String(), nil
			case "error":
				var errRes struct {
					Error string `json:"error"`
				}
				_ = json.Unmarshal([]byte(dataStr), &errRes)
				fmt.Printf("\n%s[❌ Błąd: %s]%s\n", CRed, errRes.Error, CReset)
				return fullReply.String(), fmt.Errorf("%s", errRes.Error)
			}
		}
	}

	fmt.Println()
	return fullReply.String(), nil
}

func runSupport(args []string) error {
	reader := bufio.NewReader(os.Stdin)

	// Subcommands
	if len(args) > 0 {
		cmd := strings.ToLower(args[0])
		switch cmd {
		case "logout":
			p := getSupportSessionPath()
			_ = os.Remove(p)
			fmt.Printf("%s✓ Wylogowano z portalu wsparcia Hyperself.%s\n", CGreen, CReset)
			return nil

		case "login":
			_, err := interactiveLogin(reader)
			return err

		case "status":
			sess, err := loadSupportSession()
			if err != nil || !checkSessionValid(sess) {
				fmt.Printf("%s○ Brak aktywnej sesji wsparcia (użyj 'brain support login')%s\n", CYellow, CReset)
				return nil
			}
			fmt.Printf("%s● Zalogowano do Hyperself Support:%s\n", CGreen, CReset)
			fmt.Printf("  • Imię/Nazwisko: %s\n", sess.User.Name)
			fmt.Printf("  • Adres e-mail:  %s\n", sess.User.Email)
			fmt.Printf("  • Rola w systemie: %s\n", sess.User.Role)
			fmt.Printf("  • Serwer API:    %s\n", getSupportBaseURL())
			return nil

		case "grant", "revoke":
			fmt.Printf("%sbrain support %s: mechanizm grant/revoke połączony z sesjami serwisowymi w portalu %s.%s\n", CYellow, cmd, getSupportBaseURL(), CReset)
			fmt.Printf("%sAby rozpocząć interaktywną sesję serwisową, uruchom: 'brain support'%s\n", CDim, CReset)
			return nil
		}
	}

	// Ensure authenticated session
	sess, err := ensureSession(reader)
	if err != nil {
		return err
	}

	// One-shot message mode: brain support "jak dodać nowego klienta?"
	if len(args) > 0 {
		question := strings.Join(args, " ")
		chatID := fmt.Sprintf("sup_cli_%d_%04d", time.Now().Unix(), rand.Intn(10000))

		fmt.Printf("\n%s[Ty] > %s%s\n", CCyan, question, CReset)
		fmt.Printf("%s[Asystent] > %s", CGreen, CReset)

		convo := []ChatMsg{{Role: "user", Content: question}}
		_, err := sendChatStream(sess, chatID, convo)
		return err
	}

	// Interactive REPL Session
	fmt.Printf("\n%s╔══════════════════════════════════════════════════════════════════════╗%s\n", CCyan, CReset)
	fmt.Printf("%s║  ⚡ HYPERSELF SUPPORT TERMINAL — CZAT SERWISOWY CLI                 ║%s\n", CCyan, CReset)
	fmt.Printf("%s╚══════════════════════════════════════════════════════════════════════╝%s\n", CCyan, CReset)
	fmt.Printf("  %sPołączono z:%s  %s\n", CDim, CReset, getSupportBaseURL())
	fmt.Printf("  %sUżytkownik:%s   %s%s (%s)%s [%s]\n", CDim, CReset, CBold, sess.User.Name, sess.User.Email, CReset, sess.User.Role)
	fmt.Printf("  %sWskazówki:%s    Możesz zgłosić problem, zadać pytanie o system lub założyć ticket.\n", CDim, CReset)
	fmt.Printf("  %sPolecenia:%s    /exit (wyjście), /new (nowy wątek), /status (status sesji)\n\n", CDim, CReset)

	chatID := fmt.Sprintf("sup_cli_%d_%04d", time.Now().Unix(), rand.Intn(10000))
	var convo []ChatMsg

	for {
		fmt.Printf("%s%s[Ty] > %s", CBold, CCyan, CReset)
		input, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				fmt.Println("\nZakończono sesję.")
				return nil
			}
			return err
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		// Commands
		low := strings.ToLower(input)
		if low == "/exit" || low == "/quit" || low == "exit" || low == "quit" {
			fmt.Printf("\n%sDo zobaczenia! Sesja zapisana jako %s w D1.%s\n\n", CGreen, chatID, CReset)
			return nil
		}
		if low == "/new" {
			chatID = fmt.Sprintf("sup_cli_%d_%04d", time.Now().Unix(), rand.Intn(10000))
			convo = nil
			fmt.Printf("\n%s✓ Rozpoczęto nowy wątek serwisowy (%s).%s\n\n", CYellow, chatID, CReset)
			continue
		}
		if low == "/status" {
			fmt.Printf("\n%sAktywna sesja CLI:%s\n", CCyan, CReset)
			fmt.Printf("  • ID sesji:    %s\n", chatID)
			fmt.Printf("  • Wiadomości:  %d w wątku\n", len(convo))
			fmt.Printf("  • Użytkownik:  %s (%s)\n\n", sess.User.Name, sess.User.Email)
			continue
		}
		if low == "/logout" {
			p := getSupportSessionPath()
			_ = os.Remove(p)
			fmt.Printf("\n%s✓ Wylogowano z sesji wsparcia.%s\n\n", CYellow, CReset)
			return nil
		}

		convo = append(convo, ChatMsg{Role: "user", Content: input})

		fmt.Printf("%s%s[Asystent] > %s", CBold, CGreen, CReset)
		reply, err := sendChatStream(sess, chatID, convo)
		if err != nil {
			if strings.Contains(err.Error(), "SESJA_WYGASLA") {
				fmt.Printf("\n%sTwoja sesja wygasła. Zaloguj się ponownie.%s\n", CYellow, CReset)
				sess, err = interactiveLogin(reader)
				if err != nil {
					return err
				}
				// Retry sending
				fmt.Printf("%s%s[Asystent] > %s", CBold, CGreen, CReset)
				reply, err = sendChatStream(sess, chatID, convo)
				if err != nil {
					fmt.Printf("%sBłąd: %v%s\n", CRed, err, CReset)
					continue
				}
			} else {
				fmt.Printf("%sBłąd transmisji: %v%s\n", CRed, err, CReset)
				continue
			}
		}

		if reply != "" {
			convo = append(convo, ChatMsg{Role: "assistant", Content: reply})
		}
	}
}
