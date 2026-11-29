package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Terminal colors and styles
const (
	CReset   = "\033[0m"
	CBold    = "\033[1m"
	CDim     = "\033[2m"
	CRed     = "\033[31m"
	CGreen   = "\033[32m"
	CYellow  = "\033[33m"
	CCyan    = "\033[36m"
	CMagenta = "\033[35m"
)

type Config struct {
	RepoRoot        string
	BrainHost       string
	BrainURL        string
	BrainAPIToken   string
	Candidates      []string
	ClickUpToken    string
	DeepSeekAPIKey  string
}

var cfg Config

func initConfig() {
	root, _ := findRepoRoot()
	cfg.RepoRoot = root

	// 1. Load user config from ~/.config/brain/env
	home, err := os.UserHomeDir()
	if err == nil {
		loadEnvFile(filepath.Join(home, ".config", "brain", "env"))
	}

	// 2. Load repo .env if present
	if root != "" {
		loadEnvFile(filepath.Join(root, ".env"))
	}

	cfg.BrainHost = getEnvOrDefault("BRAIN_HOST", "brain")
	cfg.BrainURL = strings.TrimRight(getEnvOrDefault("BRAIN_URL", fmt.Sprintf("http://%s", cfg.BrainHost)), "/")
	cfg.BrainAPIToken = getEnvOrDefault("BRAIN_API_TOKEN", "")
	cfg.ClickUpToken = os.Getenv("CLICKUP_API_TOKEN")
	cfg.DeepSeekAPIKey = os.Getenv("DEEPSEEK_API_KEY")

	cfg.Candidates = []string{
		cfg.BrainURL,
		"http://10.50.0.20",
		"http://127.0.0.1",
	}
	if tailnet := os.Getenv("BRAIN_TAILNET"); tailnet != "" {
		cfg.Candidates = append(cfg.Candidates, fmt.Sprintf("http://%s.%s.ts.net", cfg.BrainHost, tailnet))
	}
}

func getEnvOrDefault(key, def string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return def
}

func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
			if os.Getenv(k) == "" {
				_ = os.Setenv(k, v)
			}
		}
	}
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, "config", "projects.yaml")); err == nil && !st.IsDir() {
			return dir, nil
		}
		if st, err := os.Stat(filepath.Join(dir, "sites")); err == nil && st.IsDir() {
			return dir, nil
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	// Fallback to standard locations
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, "pro", "brain"),
		filepath.Join(home, "brain"),
		filepath.Join(home, "doc"),
	}
	for _, cand := range candidates {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			if _, err := os.Stat(filepath.Join(cand, "config", "projects.yaml")); err == nil {
				return cand, nil
			}
		}
	}
	for _, cand := range candidates {
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return cand, nil
		}
	}
	return "", fmt.Errorf("could not find brain repo root")
}

func copyToClipboard(text string) bool {
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run() == nil
	}
	// Linux wl-copy or xclip
	if exec.Command("which", "wl-copy").Run() == nil {
		cmd := exec.Command("wl-copy")
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run() == nil
	}
	if exec.Command("which", "xclip").Run() == nil {
		cmd := exec.Command("xclip", "-selection", "clipboard")
		cmd.Stdin = strings.NewReader(text)
		return cmd.Run() == nil
	}
	return false
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", url)
	} else {
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
