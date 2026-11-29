package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretsLocalRoundTrip(t *testing.T) {
	dir := t.TempDir()
	// Bez prawdziwego provisioningu: wskazujemy skrypt, który tylko zostawia ślad.
	marker := filepath.Join(dir, "applied")
	script := filepath.Join(t.TempDir(), "provision.sh")
	_ = os.WriteFile(script, []byte("touch "+marker+"\n"), 0o700)
	t.Setenv("BRAIN_APPS_PROVISION", script)
	var out bytes.Buffer
	if err := runSecretsLocal(dir, "set", "tavily.api_key", strings.NewReader("tvly-123\n"), &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("set did not apply the change to apps")
	}
	st, _ := os.Stat(filepath.Join(dir, "tavily.api_key"))
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", st.Mode().Perm())
	}
	out.Reset()
	if err := runSecretsLocal(dir, "get", "tavily.api_key", nil, &out); err != nil || out.String() != "tvly-123" {
		t.Fatalf("get = %q, %v", out.String(), err)
	}
	if err := runSecretsLocal(dir, "ensure", "db.pass", nil, &out); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(filepath.Join(dir, "db.pass"))
	if len(first) != 40 {
		t.Fatalf("ensure generated %d chars, want 40", len(first))
	}
	_ = runSecretsLocal(dir, "ensure", "db.pass", nil, &out)
	second, _ := os.ReadFile(filepath.Join(dir, "db.pass"))
	if string(first) != string(second) {
		t.Fatal("ensure overwrote an existing secret")
	}
	out.Reset()
	_ = runSecretsLocal(dir, "status", "", nil, &out)
	if !strings.Contains(out.String(), "tavily.api_key") || strings.Contains(out.String(), "tvly-123") {
		t.Fatalf("status must list keys, never values: %q", out.String())
	}
}

func TestSecretsRejectsBadKeyAndMissing(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if err := runSecretsLocal(dir, "get", "../etc/passwd", nil, &out); err == nil {
		t.Fatal("path traversal key accepted")
	}
	if err := runSecretsLocal(dir, "get", "nope", nil, &out); err == nil {
		t.Fatal("missing secret returned no error")
	}
}
