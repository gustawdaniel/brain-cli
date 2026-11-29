package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

func runDocs(isPrivate bool) error {
	var url, title string
	if isPrivate {
		url = fmt.Sprintf("%s/ops/", cfg.BrainURL)
		title = "🛰️ BRAIN OPS — PRYWATNA BAZA WIEDZY (ROADMAPA & FLOTA)"
	} else {
		url = fmt.Sprintf("%s/docs/", cfg.BrainURL)
		title = "📚 BRAIN OS — DOKUMENTACJA VITEPRESS (KLIENT)"
	}
	fmt.Printf("\n%s%s%s%s\n\n", CBold, CCyan, title, CReset)
	fmt.Printf("  🔗 Adres: %s%s%s\n\n", CBold, url, CReset)
	openBrowser(url)
	return nil
}

func runNetwork(action, query string) error {
	netURL := fmt.Sprintf("%s/network", cfg.BrainURL)
	fmt.Printf("\n%s%s🌐 NETWORK TRACKER — BROWSER HISTORY EXPLORER%s\n\n", CBold, CCyan, CReset)
	fmt.Printf("  🔗 Adres Ingress: %s%s%s\n\n", CBold, netURL, CReset)
	openBrowser(netURL)
	return nil
}

var dateRegex = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func resolveJournalDate(dateStr string) string {
	now := time.Now()
	todayStr := now.Format("2006-01-02")
	yesterdayStr := now.AddDate(0, 0, -1).Format("2006-01-02")

	switch strings.ToLower(dateStr) {
	case "today", "dzis", "dziś":
		return todayStr
	case "yesterday", "wczoraj":
		return yesterdayStr
	case "":
		if now.Hour() >= 21 {
			return todayStr
		}
		return yesterdayStr
	default:
		return dateStr
	}
}

func parseJournalArgs(args []string) (action, dateStr string) {
	for _, a := range args {
		aLower := strings.ToLower(a)
		if dateRegex.MatchString(a) || aLower == "today" || aLower == "dzis" || aLower == "dziś" || aLower == "yesterday" || aLower == "wczoraj" {
			dateStr = aLower
		} else if action == "" {
			action = aLower
		}
	}

	dateStr = resolveJournalDate(dateStr)

	if action == "" {
		action = "show"
	}
	return action, dateStr
}

func runJournal(args []string) error {
	action, dateStr := parseJournalArgs(args)

	switch action {
	case "generate", "gen", "g":
		return executeJournalGenerate(dateStr)

	case "view", "v", "open":
		url := fmt.Sprintf("%s/journal/%s", cfg.BrainURL, dateStr)
		fmt.Printf("\n%s%s📅 AUTONOMICZNY DZIENNIK DNIA: %s%s\n\n", CBold, CCyan, dateStr, CReset)
		fmt.Printf("  🔗 Podgląd: %s%s%s\n\n", CBold, url, CReset)
		openBrowser(url)
		return nil

	case "raw", "r":
		return fetchJournalRaw(dateStr, false)

	case "copy", "cp", "c":
		return fetchAndCopyJournalPrompt(dateStr)

	case "prompt", "p":
		return fetchJournalPrompt(dateStr)

	case "show":
		err := fetchJournalRaw(dateStr, true)
		if err == nil {
			return nil
		}
		fmt.Printf("%sℹ️ Dziennik dla dnia %s jeszcze nie istnieje. Generowanie...%s\n", CYellow, dateStr, CReset)
		return executeJournalGenerate(dateStr)

	default:
		fmt.Printf("%sNieznana akcja dla journal: %s%s\n", CRed, action, CReset)
		fmt.Println("Użycie: brain journal [generate|view|raw|copy|prompt] [YYYY-MM-DD]")
		return fmt.Errorf("unknown action: %s", action)
	}
}

func executeJournalGenerate(dateStr string) error {
	genURL := fmt.Sprintf("%s/api/v1/journal/generate?date=%s&force=true", cfg.BrainURL, dateStr)
	fmt.Printf("\n%s%s🤖 GENEROWANIE DZIENNIKA DLA %s...%s\n", CBold, CCyan, dateStr, CReset)
	fmt.Printf("   Trwa synteza telemetrii i generowanie podsumowania AI (DeepSeek-V3)...\n")

	req, err := http.NewRequest("POST", genURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
	if cfg.BrainAPIToken != "" {
		req.Header.Set("X-Brain-Token", cfg.BrainAPIToken)
	}

	longClient := &http.Client{Timeout: 120 * time.Second}
	start := time.Now()
	resp, err := longClient.Do(req)
	if err != nil {
		fmt.Printf("%s❌ Błąd połączenia z GTD Engine (%s): %v%s\n", CRed, genURL, err, CReset)
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("%s❌ Błąd generowania (%d): %s%s\n", CRed, resp.StatusCode, string(body), CReset)
		return fmt.Errorf("status %d", resp.StatusCode)
	}

	var res struct {
		Status         string  `json:"status"`
		Date           string  `json:"date"`
		Path           string  `json:"path"`
		ExecutionTimeS float64 `json:"execution_time_s"`
		EventsCount    int     `json:"events_count"`
		Error          string  `json:"error"`
	}
	_ = json.Unmarshal(body, &res)

	elapsed := time.Since(start).Seconds()
	if res.ExecutionTimeS > 0 {
		elapsed = res.ExecutionTimeS
	}

	fmt.Printf("\n%s✓ Dziennik wygenerowany pomyślnie w %.1fs!%s\n", CGreen, elapsed, CReset)
	if res.EventsCount > 0 {
		fmt.Printf("  📊 Przeanalizowano zdarzeń: %s%d%s\n", CBold, res.EventsCount, CReset)
	}
	if res.Path != "" {
		fmt.Printf("  📄 Zapisano do pliku:       %s%s%s\n", CBold, res.Path, CReset)
	}
	viewURL := fmt.Sprintf("%s/journal/%s", cfg.BrainURL, dateStr)
	fmt.Printf("  🔗 Podgląd HTML:            %s%s%s\n", CBold, viewURL, CReset)
	fmt.Printf("  📝 Raw markdown:            %s%s/journal/%s/raw%s\n\n", CBold, cfg.BrainURL, dateStr, CReset)
	return nil
}

func fetchJournalRaw(dateStr string, quietOnNotFound bool) error {
	rawURL := fmt.Sprintf("%s/journal/%s/raw", cfg.BrainURL, dateStr)
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
	if cfg.BrainAPIToken != "" {
		req.Header.Set("X-Brain-Token", cfg.BrainAPIToken)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		if !quietOnNotFound {
			fmt.Printf("%s❌ Błąd połączenia z %s: %v%s\n", CRed, rawURL, err, CReset)
		}
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		if !quietOnNotFound {
			fmt.Printf("%s! Brak dziennika dla dnia %s (404).%s\n", CYellow, dateStr, CReset)
			fmt.Printf("  Wygeneruj go komendą: %sbrain journal generate %s%s\n", CBold, dateStr, CReset)
		}
		return fmt.Errorf("journal for %s not found", dateStr)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	fmt.Println(string(body))
	return nil
}

func fetchAndCopyJournalPrompt(dateStr string) error {
	url := fmt.Sprintf("%s/api/v1/journal/prompt?date=%s", cfg.BrainURL, dateStr)
	fmt.Printf("%s⏳ Pobieranie promptu telemetrycznego dla %s z ClickHouse...%s\n", CYellow, dateStr, CReset)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
	if cfg.BrainAPIToken != "" {
		req.Header.Set("X-Brain-Token", cfg.BrainAPIToken)
	}

	promptClient := &http.Client{Timeout: 60 * time.Second}
	resp, err := promptClient.Do(req)
	if err != nil {
		fmt.Printf("%s❌ Błąd pobierania promptu dziennika z %s: %v%s\n", CRed, url, err, CReset)
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	content := string(body)
	if copyToClipboard(content) {
		fmt.Printf("%s✓ Skopiowano prompt telemetryczny dziennika dla %s do schowka!%s\n", CGreen, dateStr, CReset)
	} else {
		fmt.Printf("%s! Nie udało się skopiować promptu do schowka.%s\n", CYellow, CReset)
	}
	return nil
}

func fetchJournalPrompt(dateStr string) error {
	url := fmt.Sprintf("%s/api/v1/journal/prompt?date=%s", cfg.BrainURL, dateStr)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
	if cfg.BrainAPIToken != "" {
		req.Header.Set("X-Brain-Token", cfg.BrainAPIToken)
	}

	promptClient := &http.Client{Timeout: 60 * time.Second}
	resp, err := promptClient.Do(req)
	if err != nil {
		fmt.Printf("%s❌ Błąd pobierania promptu dziennika z %s: %v%s\n", CRed, url, err, CReset)
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	fmt.Println(string(body))
	return nil
}

