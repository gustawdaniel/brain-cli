package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func runDone(target, note string) error {
	cleanTarget := strings.TrimLeft(strings.TrimSpace(target), "#")
	if cleanTarget == "" {
		fmt.Printf("%sPodaj ID zadania ClickUp lub slug projektu.%s\n", CRed, CReset)
		return nil
	}

	docProjectsDir := filepath.Join(cfg.RepoRoot, "doc", "projects")

	// 1. ClickUp Task ID
	if len(cleanTarget) >= 6 && len(cleanTarget) <= 16 {
		if st, err := os.Stat(filepath.Join(docProjectsDir, cleanTarget)); err != nil || !st.IsDir() {
			fmt.Printf("\n%sZamykanie zadania #%s w ClickUp...%s\n", CCyan, cleanTarget, CReset)

			// Try via Brain OS GTD Engine API
			path := fmt.Sprintf("/api/v1/tasks/%s/complete", cleanTarget)
			if note != "" {
				path += fmt.Sprintf("?note=%s", url.QueryEscape(note))
			}
			var res struct {
				Success bool `json:"success"`
			}
			if err := fetchAPI(path, "POST", nil, &res); err == nil && res.Success {
				fmt.Printf("%s✓ Zadanie #%s zostało pomyślnie oznaczone jako Complete w ClickUp!%s\n", CGreen, cleanTarget, CReset)
				if note != "" {
					fmt.Printf("  %sDodano komentarz: %s%s\n", CDim, note, CReset)
				}
				fmt.Println()
				return nil
			}

			// Fallback direct to ClickUp API
			if cfg.ClickUpToken != "" {
				reqURL := fmt.Sprintf("https://api.clickup.com/api/v2/task/%s", cleanTarget)
				candidates := []string{"Closed", "complete", "completed", "done", "Done", "closed"}
				for _, stName := range candidates {
					body, _ := json.Marshal(map[string]string{"status": stName})
					req, err := http.NewRequest("PUT", reqURL, bytes.NewReader(body))
					if err != nil {
						continue
					}
					req.Header.Set("Authorization", cfg.ClickUpToken)
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
					resp, err := httpClient.Do(req)
					if err == nil {
						resp.Body.Close()
						if resp.StatusCode == 200 || resp.StatusCode == 201 {
							fmt.Printf("%s✓ Zadanie #%s zostało pomyślnie oznaczone jako Complete w ClickUp!%s\n\n", CGreen, cleanTarget, CReset)
							return nil
						}
					}
				}
			}

			fmt.Printf("%s! Nie udało się zaktualizować zadania przez API ClickUp.%s\n\n", CYellow, CReset)
			return nil
		}
	}

	// 2. Project Slug
	projDir := filepath.Join(docProjectsDir, cleanTarget)
	if st, err := os.Stat(projDir); err != nil || !st.IsDir() {
		fmt.Printf("%sProjekt ani zadanie #%s nie istnieje.%s\n\n", CRed, cleanTarget, CReset)
		return nil
	}

	briefFile := filepath.Join(projDir, "SESSION_BRIEF.md")
	if _, err := os.Stat(briefFile); err == nil {
		dateStr := time.Now().Format("2006-01-02 15:04")
		archiveHeader := fmt.Sprintf("\n\n---\n*Zakończono: %s*\n", dateStr)
		if note != "" {
			archiveHeader += fmt.Sprintf("*Notatka: %s*\n", note)
		}
		f, err := os.OpenFile(briefFile, os.O_APPEND|os.O_WRONLY, 0644)
		if err == nil {
			_, _ = f.WriteString(archiveHeader)
			f.Close()
			fmt.Printf("%s✓ Projekt #%s: zaktualizowano SESSION_BRIEF.md.%s\n\n", CGreen, cleanTarget, CReset)
			return nil
		}
	}

	fmt.Printf("%s✓ Oznaczono #%s jako zakończone.%s\n\n", CGreen, cleanTarget, CReset)
	return nil
}
