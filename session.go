package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type ClickUpTaskDetail struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	MarkdownDescription string `json:"markdown_description"`
	Description         string `json:"description"`
	URL                 string `json:"url"`
	Status              struct {
		Status string `json:"status"`
	} `json:"status"`
	List struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"list"`
}

func fetchClickUpTask(taskID string) (*ClickUpTaskDetail, error) {
	cleanID := strings.TrimLeft(strings.TrimSpace(taskID), "#")
	var detail ClickUpTaskDetail
	path := fmt.Sprintf("/api/v1/tasks/%s", cleanID)
	if err := fetchAPI(path, "GET", nil, &detail); err == nil && detail.ID != "" {
		return &detail, nil
	}

	// Direct ClickUp API fallback if token exists
	if cfg.ClickUpToken != "" {
		reqURL := fmt.Sprintf("https://api.clickup.com/api/v2/task/%s", cleanID)
		req, err := http.NewRequest("GET", reqURL, nil)
		if err == nil {
			req.Header.Set("Authorization", cfg.ClickUpToken)
			req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
			resp, err := httpClient.Do(req)
			if err == nil && resp.StatusCode == 200 {
				defer resp.Body.Close()
				_ = json.NewDecoder(resp.Body).Decode(&detail)
				if detail.ID != "" {
					return &detail, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("could not fetch task #%s", cleanID)
}

func runSession(slug string) error {
	reader := bufio.NewReader(os.Stdin)

	// 1. Interactive picker if no slug or generic keyword
	if slug == "" || slug == "tasks" || slug == "zadania" || slug == "inbox" || slug == "next" || slug == "todo" {
		var res TasksResponse
		_ = fetchAPI("/api/v1/tasks?slim=true", "GET", nil, &res)

		var candidates []TaskItem
		seen := make(map[string]bool)
		for _, t := range append(append(res.UrgentToday, res.AIActionable...), res.Active...) {
			if !seen[t.ID] && !t.IsDeferred {
				seen[t.ID] = true
				candidates = append(candidates, t)
			}
		}

		if len(candidates) == 0 {
			fmt.Printf("%sBrak otwartych zadań w kolejce ClickUp. Wybierz projekt:%s\n", CYellow, CReset)
			return runProjects()
		}

		fmt.Printf("\n%s%s📋 WYBIERZ ZADANIE DO ROZPOCZĘCIA SESJI STRATEGICZNEJ:%s\n\n", CBold, CCyan, CReset)
		limit := 10
		if len(candidates) < limit {
			limit = len(candidates)
		}
		for idx := 0; idx < limit; idx++ {
			c := candidates[idx]
			dueInfo := ""
			if c.DueDateStr != "" {
				dueInfo = fmt.Sprintf(" %s[Termin: %s]%s", CRed, c.DueDateStr, CReset)
			}
			fmt.Printf("  %s[%2d]%s %s#%s%s %s (%s#%s%s)%s\n", CCyan, idx+1, CReset, CBold, c.ID, CReset, c.Name, CCyan, c.List, CReset, dueInfo)
		}

		fmt.Printf("\n  %s[P] Wpisz nazwę projektu (np. 'brain', 'tech', 'personal')%s\n", CDim, CReset)
		fmt.Printf("  %s[Q] Wyjdź%s\n", CDim, CReset)

		fmt.Printf("\nWybór [1-%d, domyślnie 1]: ", limit)
		line, _ := reader.ReadString('\n')
		pick := strings.TrimSpace(line)

		if strings.ToLower(pick) == "q" || strings.ToLower(pick) == "quit" || strings.ToLower(pick) == "exit" {
			return nil
		}
		if n, err := strconv.Atoi(pick); err == nil && n >= 1 && n <= limit {
			slug = candidates[n-1].ID
		} else if strings.ToLower(pick) == "p" || strings.ToLower(pick) == "projekt" || strings.ToLower(pick) == "project" {
			fmt.Print("Podaj slug projektu: ")
			pLine, _ := reader.ReadString('\n')
			slug = strings.TrimSpace(pLine)
		} else if pick != "" {
			slug = pick
		} else {
			slug = candidates[0].ID
		}
	}

	slug = strings.TrimLeft(strings.TrimSpace(slug), "#")
	if slug == "" {
		return nil
	}

	// 2. Check if slug is ClickUp task ID
	var cuTask *ClickUpTaskDetail
	docProjectsDir := filepath.Join(cfg.RepoRoot, "doc", "projects")
	if len(slug) >= 6 && len(slug) <= 16 {
		if st, err := os.Stat(filepath.Join(docProjectsDir, slug)); err != nil || !st.IsDir() {
			cuTask, _ = fetchClickUpTask(slug)
		}
	}

	var sessionPrompt, taskTitle, targetID string
	var workDir string
	if cuTask != nil {
		targetID = cuTask.ID
		taskTitle = cuTask.Name
		desc := cuTask.MarkdownDescription
		if desc == "" {
			desc = cuTask.Description
		}
		sessionPrompt = fmt.Sprintf("# Zadanie ClickUp: #%s — %s\n\nLista: %s\nStatus: %s\nURL: %s\n\n## Opis zadania:\n%s\n",
			cuTask.ID, cuTask.Name, cuTask.List.Name, cuTask.Status.Status, cuTask.URL, desc)
		workDir = cfg.RepoRoot
	} else {
		targetID = slug
		projSlug, projDef, _ := findProject(slug)
		if projSlug == "" {
			projSlug = slug
		}
		targetID = projSlug
		taskTitle = projSlug
		if projDef != nil {
			taskTitle = projDef.Name
		}

		projDir := filepath.Join(docProjectsDir, projSlug)
		briefFile := filepath.Join(projDir, "SESSION_BRIEF.md")
		readmeFile := filepath.Join(projDir, "README.md")

		var content []byte
		if b, err := os.ReadFile(briefFile); err == nil {
			content = b
		} else if b, err := os.ReadFile(readmeFile); err == nil {
			content = b
		}

		if len(content) > 0 {
			sessionPrompt = string(content)
		} else {
			sessionPrompt = fmt.Sprintf("# Projekt #%s: %s\n\nBrak pliku SESSION_BRIEF.md. Rozpocznij sesję od sformułowania planu.", projSlug, taskTitle)
		}

		// Find repo work dir if defined
		if projDef != nil && len(projDef.Repos) > 0 {
			home, _ := os.UserHomeDir()
			for _, r := range projDef.Repos {
				resolved := strings.Replace(r, "~", home, 1)
				if st, err := os.Stat(resolved); err == nil && st.IsDir() {
					workDir = resolved
					break
				}
			}
		}
		if workDir == "" {
			workDir = cfg.RepoRoot
		}
	}

	copied := copyToClipboard(sessionPrompt)

	fmt.Printf("\n%s%s✓ Załadowano kontekst sesji dla:%s %s%s (%s)%s\n", CBold, CGreen, CReset, CBold, taskTitle, targetID, CReset)
	if copied {
		fmt.Printf("%s📋 Pełny prompt i kontekst został automatycznie SKOPIOWANY do Twojego schowka!%s\n", CGreen, CReset)
		fmt.Printf("%sWklej go (Cmd+V / Ctrl+V) w aktywnej sesji Antigravity IDE lub Claude Code.%s\n\n", CDim, CReset)
	}

	fmt.Printf("%sKatalog roboczy:%s %s\n\n", CBold, CReset, workDir)
	fmt.Printf("%sWybierz narzędzie do uruchomienia sesji:%s\n", CBold, CReset)
	fmt.Printf("  %s[1]%s Claude Code (polecane dla złożonych zadań)\n", CCyan, CReset)
	fmt.Printf("  %s[2]%s Aider (DeepSeek-V3 — edycja kodu w repo)\n", CCyan, CReset)
	fmt.Printf("  %s[3]%s Aider (Claude 3.7 Sonnet)\n", CCyan, CReset)
	fmt.Printf("  %s[4]%s Pi (pi.dev)\n", CCyan, CReset)
	fmt.Printf("  %s[5]%s Zakończ (używam Antigravity IDE przez wklejenie ze schowka)\n", CCyan, CReset)

	fmt.Print("\nWybór [1-5, domyślnie 5]: ")
	line, _ := reader.ReadString('\n')
	choice := strings.TrimSpace(line)
	if choice == "" {
		choice = "5"
	}

	ranHarness := false
	switch choice {
	case "1":
		fmt.Printf("\n%s🚀 Uruchamiam Claude Code w %s...%s\n", CGreen, workDir, CReset)
		claudeMD := filepath.Join(workDir, "CLAUDE.md")
		_ = os.WriteFile(claudeMD, []byte(fmt.Sprintf("# Kontekst: #%s (%s)\n\n%s\n", targetID, taskTitle, sessionPrompt)), 0644)
		msg := fmt.Sprintf("Rozpoczynamy sesję roboczą nad #%s: '%s'. Kontekst zapisano w CLAUDE.md. Przedstaw plan działania.", targetID, taskTitle)
		cmd := exec.Command("claude", msg)
		cmd.Dir = workDir
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		_ = cmd.Run()
		_ = os.Remove(claudeMD)
		ranHarness = true
	case "2":
		fmt.Printf("\n%s🚀 Uruchamiam Aider (DeepSeek-V3) w %s...%s\n", CGreen, workDir, CReset)
		taskMD := filepath.Join(workDir, ".aider.task.md")
		_ = os.WriteFile(taskMD, []byte(fmt.Sprintf("# #%s: %s\n\n%s\n", targetID, taskTitle, sessionPrompt)), 0644)
		cmd := exec.Command("aider", "--model", "deepseek/deepseek-chat", "--read", taskMD)
		cmd.Dir = workDir
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		_ = cmd.Run()
		_ = os.Remove(taskMD)
		ranHarness = true
	case "3":
		fmt.Printf("\n%s🚀 Uruchamiam Aider (Sonnet) w %s...%s\n", CGreen, workDir, CReset)
		taskMD := filepath.Join(workDir, ".aider.task.md")
		_ = os.WriteFile(taskMD, []byte(fmt.Sprintf("# #%s: %s\n\n%s\n", targetID, taskTitle, sessionPrompt)), 0644)
		cmd := exec.Command("aider", "--sonnet", "--read", taskMD)
		cmd.Dir = workDir
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		_ = cmd.Run()
		_ = os.Remove(taskMD)
		ranHarness = true
	case "4":
		fmt.Printf("\n%s🚀 Uruchamiam Pi w %s...%s\n", CGreen, workDir, CReset)
		cmd := exec.Command("pi")
		cmd.Dir = workDir
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		_ = cmd.Run()
		ranHarness = true
	default:
		fmt.Printf("\n%s✓ Gotowe. Wklej prompt do sesji w Antigravity IDE.%s\n\n", CGreen, CReset)
	}

	// Post-session prompt if run interactively
	if ranHarness && cuTask != nil {
		fmt.Printf("\n%sSesja robocza zakończona. Co zrobić z zadaniem #%s '%s'?%s\n", CBold, cuTask.ID, cuTask.Name, CReset)
		fmt.Printf("  %s[1]%s Zamknij jako zakończone w ClickUp\n", CCyan, CReset)
		fmt.Printf("  %s[2]%s Pozostaw otwarte\n", CCyan, CReset)
		fmt.Print("Wybór [1/2, domyślnie 2]: ")
		pLine, _ := reader.ReadString('\n')
		if strings.TrimSpace(pLine) == "1" {
			_ = runDone(cuTask.ID, "Zakończono w sesji CLI")
		}
	}

	return nil
}
