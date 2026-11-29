package main

import (
	"os"
	"path/filepath"
	"strings"
)

const sshInclude = "Include ~/.ssh/brain/*.conf"

// sshInstall writes the site's entries to ~/.ssh/brain/<site>.conf and makes sure
// ~/.ssh/config includes that directory. The Include goes first: ssh takes the
// first value it finds, and an Include after a Host block would only apply there.
func sshInstall(s *Site) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".ssh", "brain")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, s.Site+".conf")
	if err := os.WriteFile(path, []byte(sshConfig(s)), 0o600); err != nil {
		return "", err
	}

	cfg := filepath.Join(home, ".ssh", "config")
	cur, err := os.ReadFile(cfg)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	for _, line := range strings.Split(string(cur), "\n") {
		if strings.TrimSpace(line) == sshInclude {
			return path, nil
		}
	}
	if len(cur) > 0 {
		if err := os.WriteFile(cfg+".bak-brain", cur, 0o600); err != nil {
			return "", err
		}
	}
	return path, os.WriteFile(cfg, []byte(sshInclude+"\n\n"+string(cur)), 0o600)
}
