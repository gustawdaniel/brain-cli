package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

var httpClient = &http.Client{
	Timeout: 20 * time.Second,
}

func ensureTailscale() {
	out, err := exec.Command("tailscale", "status", "--json").Output()
	if err != nil {
		return
	}
	var st struct {
		BackendState string `json:"BackendState"`
	}
	if err := json.Unmarshal(out, &st); err == nil && st.BackendState == "Running" {
		return
	}
	fmt.Fprintf(os.Stderr, "%sTailscale wyłączony — uruchamiam `tailscale up`...%s\n", CDim, CReset)
	_ = exec.Command("tailscale", "up").Run()
	time.Sleep(1 * time.Second)
}

func probeEndpoint(base string) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/health", base), nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
	req.Header.Set("X-Brain-Token", cfg.BrainAPIToken)

	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func getReachableURL() string {
	ensureTailscale()
	for _, base := range cfg.Candidates {
		if probeEndpoint(base) {
			return base
		}
	}
	return cfg.Candidates[0]
}

func fetchAPI(path string, method string, reqBody any, target any) error {
	var body []byte
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		body = b
	}

	ensureTailscale()

	var errs []string
	for _, base := range cfg.Candidates {
		fullURL := fmt.Sprintf("%s%s", base, path)
		var bodyReader io.Reader
		if body != nil {
			bodyReader = bytes.NewReader(body)
		}
		req, err := http.NewRequest(method, fullURL, bodyReader)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", base, err))
			continue
		}
		req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
		req.Header.Set("X-Brain-Token", cfg.BrainAPIToken)
		req.Header.Set("Accept-Encoding", "gzip")
		if reqBody != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", base, err))
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 400 {
			errs = append(errs, fmt.Sprintf("%s: HTTP %d", base, resp.StatusCode))
			continue
		}

		var reader io.Reader = resp.Body
		if resp.Header.Get("Content-Encoding") == "gzip" {
			gz, err := gzip.NewReader(resp.Body)
			if err != nil {
				return err
			}
			defer gz.Close()
			reader = gz
		}

		if target != nil {
			return json.NewDecoder(reader).Decode(target)
		}
		return nil
	}
	if len(errs) > 0 {
		return fmt.Errorf("żaden endpoint Brain OS nie odpowiedział:\n  %s", strings.Join(errs, "\n  "))
	}
	return fmt.Errorf("could not reach any Brain OS endpoint")
}

func postFormAPI(path string, data url.Values, target any) error {
	ensureTailscale()
	bodyStr := data.Encode()

	var lastErr error
	for _, base := range cfg.Candidates {
		fullURL := fmt.Sprintf("%s%s", base, path)
		req, err := http.NewRequest("POST", fullURL, strings.NewReader(bodyStr))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", "BrainCLI/2.0 (Go)")
		req.Header.Set("X-Brain-Token", cfg.BrainAPIToken)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept-Encoding", "gzip")

		resp, err := httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode >= 400 {
			lastErr = fmt.Errorf("HTTP %d from %s", resp.StatusCode, fullURL)
			continue
		}

		var reader io.Reader = resp.Body
		if resp.Header.Get("Content-Encoding") == "gzip" {
			gz, err := gzip.NewReader(resp.Body)
			if err != nil {
				return err
			}
			defer gz.Close()
			reader = gz
		}

		if target != nil {
			return json.NewDecoder(reader).Decode(target)
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("could not reach any Brain OS endpoint")
}
