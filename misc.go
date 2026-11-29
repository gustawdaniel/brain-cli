package main

import (
	"fmt"
	"io"
	"net/http"
	"time"
)

func runDocs() error {
	url := fmt.Sprintf("%s/docs", cfg.BrainURL)
	fmt.Printf("\n%s%s📚 BRAIN OS — DOKUMENTACJA VITEPRESS%s\n\n", CBold, CCyan, CReset)
	fmt.Printf("  🔗 Adres dokumentacji: %s%s%s\n\n", CBold, url, CReset)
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

func runJournal(subaction, dateStr string) error {
	now := time.Now()
	todayStr := now.Format("2006-01-02")
	yesterdayStr := now.AddDate(0, 0, -1).Format("2006-01-02")

	if dateStr == "" {
		if now.Hour() >= 21 {
			dateStr = todayStr
		} else {
			dateStr = yesterdayStr
		}
	}

	url := fmt.Sprintf("%s/api/v1/journal/prompt?date=%s", cfg.BrainURL, dateStr)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
	req.Header.Set("X-Brain-Token", cfg.BrainAPIToken)

	resp, err := httpClient.Do(req)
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
	if subaction == "copy" {
		if copyToClipboard(content) {
			fmt.Printf("%s✓ Skopiowano prompt dziennika dla %s do schowka!%s\n", CGreen, dateStr, CReset)
		} else {
			fmt.Printf("%s! Nie udało się skopiować do schowka.%s\n", CYellow, CReset)
		}
		return nil
	}

	fmt.Println(content)
	return nil
}
