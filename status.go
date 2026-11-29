package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type ServiceCheck struct {
	ID   string
	Desc string
}

func runStatus() error {
	osName := "Linux"
	if runtime.GOOS == "darwin" {
		osName = "macOS"
	}
	fmt.Printf("\n%s🩺 STAN USŁUG BRAIN OS (%s):%s\n\n", CBold, osName, CReset)

	if runtime.GOOS == "darwin" {
		services := []ServiceCheck{
			{"com.brain.window-tracker", "macOS Focus & Window Tracker"},
			{"com.brain.keylogger", "Rust Keylogger (CGEventTap + SQLite)"},
			{"com.brain.keystroke-forwarder", "Keystroke OTLP Forwarder (SigNoz/ClickHouse)"},
			{"com.brain.beszel-agent", "Beszel Hardware Telemetry Agent (:4560)"},
			{"com.brain.llm-agent-watcher", "LLM Agent Transcript Watcher (Postgres)"},
			{"com.brain.llm-extension-logger", "Browser Extension Diagnostic Logger (:3040)"},
			{"com.brain.browser-sync", "Browser History ClickHouse Sync"},
		}

		outBytes, _ := exec.Command("launchctl", "list").Output()
		outStr := string(outBytes)

		for _, s := range services {
			isActive := strings.Contains(outStr, s.ID)
			badge := fmt.Sprintf("%s● AKTYWNY%s", CGreen, CReset)
			if !isActive {
				badge = fmt.Sprintf("%s○ NIEAKTYWNY%s", CRed, CReset)
			}
			fmt.Printf("  %-20s %s%-32s%s — %s\n", badge, CBold, s.ID, CReset, s.Desc)
		}

		// Stare etykiety z instalacji sprzed zmiany nazw (com.daniel.*) — jeśli
		// wiszą w launchd, dublują zbieranie i blokują lock keyloggera.
		legacy := []string{"com.daniel.window-tracker", "com.daniel.keylogger", "com.daniel.keystroke-forwarder"}
		var found []string
		for _, id := range legacy {
			if strings.Contains(outStr, id) {
				found = append(found, id)
			}
		}
		if len(found) > 0 {
			fmt.Printf("\n%s⚠️  Stare etykiety launchd (sprzed zmiany na com.brain.*): %s%s\n", CYellow, strings.Join(found, ", "), CReset)
			for _, id := range found {
				fmt.Printf("    launchctl bootout gui/$(id -u)/%s\n", id)
			}
			fmt.Printf("    (pliki: ~/Library/LaunchAgents/<etykieta>.plist — usuń po bootout)\n")
		}
	} else {
		// Unit names as installed by apps/agents/bundle (user units).
		services := []ServiceCheck{
			{"window-tracker.service", "Focus & Window Tracker"},
			{"keylogger.service", "Keylogger (evdev → SQLite)"},
			{"keystroke-forwarder.service", "Keystroke OTLP Forwarder"},
			{"brain-browser-sync.timer", "Browser History → ClickHouse (timer)"},
			{"beszel-agent.service", "Beszel Hardware Telemetry Agent (:4560)"},
			{"llm-agent-watcher.service", "LLM Agent Transcript Watcher"},
		}

		for _, s := range services {
			isActive := linuxUnitActive(s.ID)
			// Beszel is often run as a Docker container instead of a unit
			if !isActive && s.ID == "beszel-agent.service" {
				out, _ := exec.Command("docker", "inspect", "-f", "{{.State.Running}}", "beszel-agent").Output()
				isActive = strings.TrimSpace(string(out)) == "true"
			}
			badge := fmt.Sprintf("%s● AKTYWNY%s", CGreen, CReset)
			if !isActive {
				badge = fmt.Sprintf("%s○ NIEAKTYWNY%s", CRed, CReset)
			}
			fmt.Printf("  %-20s %s%-28s%s — %s\n", badge, CBold, s.ID, CReset, s.Desc)
		}
	}

	// Remote Brain GTD Engine
	activeURL := getReachableURL()
	engineOK := probeEndpoint(activeURL)
	engineBadge := fmt.Sprintf("%s● AKTYWNY%s", CGreen, CReset)
	if !engineOK {
		engineBadge = fmt.Sprintf("%s○ NIEAKTYWNY%s", CRed, CReset)
	}
	engineName := fmt.Sprintf("brain-gtd-engine (%s)", cfg.BrainHost)
	fmt.Printf("  %-20s %s%-28s%s — Ingest & Fast Router (%s)\n", engineBadge, CBold, engineName, CReset, activeURL)

	// GTD Inbox / DB check
	var items []InboxRecentItem
	err := fetchAPI("/api/v1/recent?limit=1", "GET", nil, &items)
	if err == nil {
		fmt.Printf("\n  📦 %sBaza wiedzy & GTD Inbox:%s Połączono z PostgreSQL na %s\n", CCyan, CReset, cfg.BrainHost)
	} else {
		fmt.Printf("\n  📦 %sBaza wiedzy & GTD Inbox:%s %sBrak połączenia (%v)%s\n", CCyan, CReset, CRed, err, CReset)
	}
	fmt.Println()

	return nil
}

func runDoctor() error {
	fmt.Printf("\n%s%s🧑‍⚕️ BRAIN DOCTOR — KOMPLEKSOWA DIAGNOSTYKA SYSTEMU%s\n\n", CBold, CCyan, CReset)

	// 1. Tailscale status
	fmt.Printf("%s1. Sieć Tailscale:%s\n", CBold, CReset)
	out, err := exec.Command("tailscale", "status").Output()
	if err != nil {
		fmt.Printf("  %s❌ Tailscale nie jest dostępny lub nie działa.%s\n", CRed, CReset)
	} else {
		lines := strings.Split(string(out), "\n")
		fmt.Printf("  %s✓ Tailscale działa (%d węzłów w sieci)%s\n", CGreen, len(lines), CReset)
	}

	// 2. Local services
	_ = runStatus()

	// 3. Secrets status
	fmt.Printf("%s3. Weryfikacja sekretów:%s\n", CBold, CReset)
	_ = runSecrets("status", "")

	// 4. Google Calendar diagnostics
	fmt.Printf("%s4. Integracja Google Calendar:%s\n", CBold, CReset)
	checkGoogleCalendarDoctor()

	return nil
}

func checkGoogleCalendarDoctor() {
	candidates := []string{
		os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"),
		"/brain/google_calendar_credentials.json",
		"/etc/brain/google_calendar_credentials.json",
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".config", "brain", "google_calendar_credentials.json"),
			filepath.Join(home, "brain", "google_calendar_credentials.json"),
		)
	}

	var foundPath string
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() > 0 {
			foundPath = p
			break
		}
	}

	if foundPath != "" {
		data, err := os.ReadFile(foundPath)
		if err == nil {
			var sa struct {
				Type        string `json:"type"`
				ClientEmail string `json:"client_email"`
				ProjectId   string `json:"project_id"`
			}
			if json.Unmarshal(data, &sa) == nil && sa.ClientEmail != "" {
				fmt.Printf("  %s✓ Service Account skonfigurowany: %s (projekt: %s)%s\n", CGreen, sa.ClientEmail, sa.ProjectId, CReset)
				fmt.Printf("    %sWskazówka: Twój prywatny kalendarz musi być udostępniony dla tego adresu z uprawnieniem 'Wprowadzanie zmian'.%s\n", CCyan, CReset)
				fmt.Printf("    %sBez ID kalendarza konto serwisowe pisze do własnego kalendarza, którego nie zobaczysz:%s\n", CCyan, CReset)
				fmt.Printf("      %sbrain secrets set google.calendar_id%s  (Ustawienia kalendarza → Integracja → Identyfikator kalendarza), potem ponowny provisioning instancji apps\n", CBold, CReset)
				return
			}
		}
		fmt.Printf("  %s✓ Plik poświadczeń obecny: %s%s\n", CGreen, foundPath, CReset)
		return
	}

	fmt.Printf("  %s⚠️ Google Calendar nie jest połączony (wydarzenia głosowe trafiają awaryjnie do ClickUp).%s\n", CYellow, CReset)
	fmt.Printf("    Aby połączyć: %sbrain secrets set google.calendar_credentials < service_account.json%s\n", CBold, CReset)
}

// linuxUnitActive reports whether a systemd unit is active as a user unit
// (how the agent bundle installs collectors) or as a system unit.
func linuxUnitActive(unit string) bool {
	for _, args := range [][]string{{"--user", "is-active", unit}, {"is-active", unit}} {
		out, _ := exec.Command("systemctl", args...).Output()
		if strings.TrimSpace(string(out)) == "active" {
			return true
		}
	}
	return false
}
