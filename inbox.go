package main

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
)

type InboxRecentItem struct {
	ItemType     string `json:"item_type"`
	ProjectSlug  string `json:"project_slug"`
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	Target       string `json:"target"`
	ClickUpURL   string `json:"clickup_url"`
	MarkdownPath string `json:"markdown_path"`
	CreatedAt    string `json:"created_at"`
}

type VoiceInboxResponse struct {
	Status   string `json:"status"`
	Decision struct {
		Type        string `json:"type"`
		Target      string `json:"target"`
		ProjectSlug string `json:"project_slug"`
		Title       string `json:"title"`
	} `json:"decision"`
	ClickUp struct {
		TaskURL string `json:"task_url"`
	} `json:"clickup"`
	Calendar struct {
		HTMLLink string `json:"html_link"`
	} `json:"calendar"`
	Markdown struct {
		FilePath string `json:"file_path"`
	} `json:"markdown"`
	Notification string `json:"notification"`
}

func runInbox(args []string, limit int) error {
	rawText := strings.TrimSpace(strings.Join(args, " "))

	// Check if stdin has data
	if rawText == "" {
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) == 0 {
			b, err := io.ReadAll(os.Stdin)
			if err == nil {
				rawText = strings.TrimSpace(string(b))
			}
		}
	}

	if rawText != "" {
		return sendInboxThought(rawText)
	}

	if limit <= 0 {
		limit = 15
	}
	return showRecentInbox(limit)
}

func sendInboxThought(text string) error {
	fmt.Printf("\n%s%s🧠 WYSYŁANIE MYŚLI DO INBOXA GTD...%s\n", CBold, CCyan, CReset)
	fmt.Printf("  %sTreść: \"%s\"%s\n", CDim, text, CReset)

	form := url.Values{}
	form.Set("text", text)

	var res VoiceInboxResponse
	if err := postFormAPI("/api/v1/voice/inbox", form, &res); err != nil {
		fmt.Printf("\n%s❌ Błąd podczas wysyłania do silnika GTD na %s: %v%s\n\n", CRed, cfg.BrainURL, err, CReset)
		return err
	}

	itemType := strings.ToUpper(res.Decision.Type)
	if itemType == "" {
		itemType = "NOTE"
	}
	targetBadge := fmt.Sprintf("%s[👤 Ty]%s", CGreen, CReset)
	if res.Decision.Target == "ai_agent" {
		targetBadge = fmt.Sprintf("%s[🤖 AI]%s", CCyan, CReset)
	}
	slug := res.Decision.ProjectSlug
	if slug == "" {
		slug = "inbox"
	}
	slugBadge := fmt.Sprintf("%s#%-18s%s", CYellow, slug, CReset)
	title := res.Decision.Title
	if title == "" {
		if len(text) > 60 {
			title = text[:60] + "..."
		} else {
			title = text
		}
	}

	fmt.Printf("\n%s%s✓ Zapisano i sklasyfikowano w GTD!%s\n\n", CBold, CGreen, CReset)
	fmt.Printf("  %s[%s]%s %s %s%s%s %s\n", CBold, itemType, CReset, slugBadge, CBold, title, CReset, targetBadge)

	if res.Notification != "" && res.Notification != title {
		fmt.Printf("     📝 %s\n", res.Notification)
	}
	if res.ClickUp.TaskURL != "" {
		fmt.Printf("     🎯 ClickUp:   %s%s%s\n", CCyan, res.ClickUp.TaskURL, CReset)
	}
	if res.Calendar.HTMLLink != "" {
		fmt.Printf("     📅 Kalendarz: %s%s%s\n", CCyan, res.Calendar.HTMLLink, CReset)
	}
	if res.Markdown.FilePath != "" {
		fmt.Printf("     📁 Notatka:   %s%s%s\n", CDim, res.Markdown.FilePath, CReset)
	}
	fmt.Println()
	return nil
}

func showRecentInbox(limit int) error {
	fmt.Printf("\n%s%s📥 KOKPIT PRZEGLĄDU MYŚLI (GTD INBOX)%s\n\n", CBold, CCyan, CReset)

	var items []InboxRecentItem
	path := fmt.Sprintf("/api/v1/recent?limit=%d", limit)
	if err := fetchAPI(path, "GET", nil, &items); err != nil {
		fmt.Printf("%s❌ Błąd podczas pobierania skrzynki GTD: %v%s\n\n", CRed, err, CReset)
		return err
	}

	if len(items) == 0 {
		fmt.Printf("  %sBrak zarejestrowanych myśli w skrzynce.%s\n\n", CDim, CReset)
		return nil
	}

	fmt.Printf("Ostatnie %s%d%s wpisów zarejestrowanych w skrzynce:\n\n", CBold, len(items), CReset)
	for _, it := range items {
		targetBadge := fmt.Sprintf("%s[👤 Ty]%s", CGreen, CReset)
		if it.Target == "ai_agent" {
			targetBadge = fmt.Sprintf("%s[🤖 AI]%s", CCyan, CReset)
		}
		itemType := strings.ToUpper(it.ItemType)
		if itemType == "" {
			itemType = "INBOX"
		}
		typeBadge := fmt.Sprintf("%s[%s]%s", CBold, itemType, CReset)
		slug := it.ProjectSlug
		if slug == "" {
			slug = "inbox"
		}
		slugBadge := fmt.Sprintf("%s#%-18s%s", CYellow, slug, CReset)

		ts := it.CreatedAt
		if len(ts) >= 16 {
			ts = strings.Replace(ts[:16], "T", " ", 1)
		}

		fmt.Printf("  %s %s %s%s%s %s\n", typeBadge, slugBadge, CBold, it.Title, CReset, targetBadge)
		fmt.Printf("     %sData: %s%s\n", CDim, ts, CReset)
		if it.Summary != "" && it.Summary != it.Title {
			fmt.Printf("     📝 %s\n", it.Summary)
		}
		if it.ClickUpURL != "" {
			fmt.Printf("     🎯 ClickUp: %s%s%s\n", CCyan, it.ClickUpURL, CReset)
		}
		if it.MarkdownPath != "" {
			fmt.Printf("     📁 Notatka: %s%s%s\n", CDim, it.MarkdownPath, CReset)
		}
		fmt.Println()
	}

	fmt.Printf("%sWskazówka: Aby otworzyć zadanie w przeglądarce, kliknij link ClickUp.%s\n\n", CDim, CReset)
	return nil
}
