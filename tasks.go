package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type TasksResponse struct {
	SyncedAgeS   *float64   `json:"synced_age_s"`
	Active       []TaskItem `json:"active"`
	Deferred     []TaskItem `json:"deferred"`
	UrgentToday  []TaskItem `json:"urgent_today"`
	AIActionable []TaskItem `json:"ai_actionable"`
	NoDueDate    []TaskItem `json:"no_due_date"`
	ToDecide     []TaskItem `json:"to_decide"`
	ToReview     []TaskItem `json:"to_review"`
	MyWorkToday  []TaskItem `json:"my_work_today"`
	MyWorkMin    int        `json:"my_work_minutes"`
	MyWorkNoEst  int        `json:"my_work_unestimated"`
	CapacityMin  int        `json:"capacity_minutes"`
	Inbox        []TaskItem `json:"inbox"`
	WaitingDue   []TaskItem `json:"waiting_due"`
	AIInProgress []TaskItem `json:"ai_in_progress"`
}

type TaskItem struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	List        string   `json:"list"`
	DueDate     *float64 `json:"due_date"`
	DueDateStr  string   `json:"due_date_str"`
	URL         string   `json:"url"`
	Tags        []string `json:"tags"`
	Status      string   `json:"status"`
	IsDeferred  bool     `json:"is_deferred"`
	EstimateMin *int     `json:"time_estimate_min"`
}

func runTasks(filter, tag string, showAll bool) error {
	fmt.Printf("\n%s%s📋 BRAIN TASKS — ŻYWA KOLEJKA GTD (CLICKUP & TELEFON)%s\n\n", CBold, CCyan, CReset)

	allParam := "false"
	if showAll {
		allParam = "true"
	}
	path := fmt.Sprintf("/api/v1/tasks?slim=true&all=%s", allParam)

	var res TasksResponse
	if err := fetchAPI(path, "GET", nil, &res); err != nil {
		fmt.Printf("%s❌ Nie udało się pobrać zadań z Brain OS (%s): %v%s\n", CRed, cfg.BrainURL, err, CReset)
		fmt.Printf("Sprawdź połączenie z węzłem '%s' (`tailscale status` lub `ssh %s`).\n\n", cfg.BrainHost, cfg.BrainHost)
		return err
	}

	if res.SyncedAgeS != nil && *res.SyncedAgeS > 30 {
		min := int(*res.SyncedAgeS) / 60
		sec := int(*res.SyncedAgeS) % 60
		fmt.Printf("%s⚠️  ClickUp nie odpowiedział — dane z ostatniej synchronizacji (%d min %d s temu).%s\n\n", CYellow, min, sec, CReset)
	}

	filterItem := func(t TaskItem) bool {
		if tag != "" && !hasTag(t, tag) {
			return false
		}
		if filter == "" {
			return true
		}
		fl := strings.ToLower(filter)
		return strings.Contains(strings.ToLower(t.Name), fl) ||
			strings.Contains(strings.ToLower(t.List), fl) ||
			strings.Contains(strings.ToLower(t.ID), fl)
	}

	seenIDs := make(map[string]bool)

	// 0. Daily AI loop block: decisions the AI waits for, then AI results to accept.
	printLoopSection := func(title, color, empty string, items []TaskItem) {
		var shown []TaskItem
		for _, t := range items {
			if filterItem(t) {
				shown = append(shown, t)
			}
		}
		if len(shown) == 0 {
			fmt.Printf("%s✓ %s%s\n\n", CDim, empty, CReset)
			return
		}
		fmt.Printf("%s%s%s (%d):%s\n", CBold, color, title, len(shown), CReset)
		for _, t := range shown {
			seenIDs[t.ID] = true
			due := ""
			if t.DueDateStr != "" {
				due = fmt.Sprintf(" %s[Termin: %s]%s", CDim, t.DueDateStr, CReset)
			}
			fmt.Printf("  • %s#%s%s %s%s%s %s#%s%s%s\n", CBold, t.ID, CReset, CBold, t.Name, CReset, CCyan, t.List, CReset, due)
			fmt.Printf("    🔗 %s%s%s\n", CDim, t.URL, CReset)
		}
		fmt.Println()
	}
	// Task flow (doc/gtd/2026-12-04-flow-zadan.md), always in this order.
	printLoopSection("❓ DO DECYZJI (needs decision)", CYellow, "Brak decyzji do podjęcia.", res.ToDecide)
	printLoopSection("📥 DO ODBIORU (in review)", CCyan, "Nic nie czeka na odbiór.", res.ToReview)

	// 3. Own work due today; tasks overdue by more than a week collapse into a count.
	nowTs := float64(time.Now().Unix())
	var work []TaskItem
	olderOverdue := 0
	for _, t := range res.MyWorkToday {
		if seenIDs[t.ID] || !filterItem(t) {
			continue
		}
		if !showAll && t.DueDate != nil && (nowTs-*t.DueDate) > 7*86400 {
			olderOverdue++
			continue
		}
		work = append(work, t)
	}
	if len(work) == 0 {
		fmt.Printf("%s✓ Brak twojej roboty z terminem na dziś.%s\n", CGreen, CReset)
	} else {
		// Load counts only what is shown (tasks overdue by more than a week are collapsed above).
		minutes, unestimated := 0, 0
		for _, t := range work {
			if t.EstimateMin != nil && *t.EstimateMin > 0 {
				minutes += *t.EstimateMin
			} else {
				unestimated++
			}
		}
		load := fmt.Sprintf("%dh%02dm / pojemność %dh", minutes/60, minutes%60, res.CapacityMin/60)
		if unestimated > 0 {
			load += fmt.Sprintf(", %d bez estymaty", unestimated)
		}
		color := CGreen
		if minutes > res.CapacityMin {
			color = CRed
		}
		fmt.Printf("%s%s🔨 TWOJA ROBOTA DZIŚ (%d) %s[%s]%s\n", CBold, CRed, len(work), color, load, CReset)
		for _, t := range work {
			seenIDs[t.ID] = true
			est := ""
			if t.EstimateMin != nil && *t.EstimateMin > 0 && !strings.Contains(t.Name, fmt.Sprintf("%d min", *t.EstimateMin)) {
				est = fmt.Sprintf(" %s· %d min%s", CDim, *t.EstimateMin, CReset)
			}
			due := fmt.Sprintf("%s[Termin: %s]%s", CRed, t.DueDateStr, CReset)
			fmt.Printf("  • %s#%s%s %s%s%s%s %s#%s%s %s\n", CBold, t.ID, CReset, CBold, t.Name, CReset, est, CCyan, t.List, CReset, due)
			fmt.Printf("    🔗 %s%s%s\n", CDim, t.URL, CReset)
		}
	}
	if olderOverdue > 0 {
		fmt.Printf("  %s⚠️  %d zadań przeterminowanych o ponad tydzień (brain tasks --all)%s\n", CDim, olderOverdue, CReset)
	}
	fmt.Println()

	// 4. Intake list: new items to recognise (AI proposals for them sit in "in review").
	var inbox []TaskItem
	for _, t := range res.Inbox {
		if !seenIDs[t.ID] && filterItem(t) {
			inbox = append(inbox, t)
			seenIDs[t.ID] = true
		}
	}
	if len(inbox) > 0 {
		fmt.Printf("%s%s🗂️  INBOX DO ROZPOZNANIA (%d):%s\n", CBold, CMagenta, len(inbox), CReset)
		limit := 5
		if showAll || len(inbox) < limit {
			limit = len(inbox)
		}
		for _, t := range inbox[:limit] {
			fmt.Printf("  • %s#%s%s %s\n", CBold, t.ID, CReset, t.Name)
		}
		if len(inbox) > limit {
			fmt.Printf("    %s... i %d kolejnych (brain tasks --all)%s\n", CDim, len(inbox)-limit, CReset)
		}
		fmt.Println()
	}

	printFlowSection := func(title, color string, items []TaskItem) {
		var shown []TaskItem
		for _, t := range items {
			if !seenIDs[t.ID] && filterItem(t) {
				shown = append(shown, t)
				seenIDs[t.ID] = true
			}
		}
		if len(shown) == 0 {
			return
		}
		fmt.Printf("%s%s%s (%d):%s\n", CBold, color, title, len(shown), CReset)
		for _, t := range shown {
			fmt.Printf("  • %s#%s%s %s %s#%s%s\n", CBold, t.ID, CReset, t.Name, CCyan, t.List, CReset)
			fmt.Printf("    🔗 %s%s%s\n", CDim, t.URL, CReset)
		}
		fmt.Println()
	}
	printFlowSection("⏳ CZEKAM NA — PRZYPOMNIENIE DZIŚ", CYellow, res.WaitingDue)
	printFlowSection("🤖 AI W TOKU", CDim, res.AIInProgress)

	// 2. Next Actions
	referenceLists := map[string]bool{"Courses": true, "Książki": true, "Tech": true, "Science": true}
	var nextActions []TaskItem
	for _, t := range res.Active {
		if seenIDs[t.ID] || !filterItem(t) {
			continue
		}
		isNA := false
		for _, tag := range t.Tags {
			if tag == "gtd-next_action" {
				isNA = true
				break
			}
		}
		if !isNA && t.DueDate == nil {
			switch t.List {
			case "Net Pocket", "brain", "Thesis", "Google Api Key":
				isNA = true
			}
		}
		if isNA {
			nextActions = append(nextActions, t)
			seenIDs[t.ID] = true
		}
	}

	if len(nextActions) > 0 {
		fmt.Printf("%s%s⚡ BIEŻĄCE NASTĘPNE DZIAŁANIA (NEXT ACTIONS / BEZ TERMINU) (%d):%s\n", CBold, CGreen, len(nextActions), CReset)
		for _, t := range nextActions {
			listBadge := fmt.Sprintf("%s#%s%s", CCyan, t.List, CReset)
			tid := fmt.Sprintf("%s#%s%s", CBold, t.ID, CReset)
			fmt.Printf("  • %s %s%s%s %s\n", tid, CBold, t.Name, CReset, listBadge)
			fmt.Printf("    🔗 %s%s%s\n", CDim, t.URL, CReset)
		}
		fmt.Println()
	}

	// 3. AI Actionable
	var aiOnly []TaskItem
	for _, t := range res.AIActionable {
		if !seenIDs[t.ID] && filterItem(t) {
			aiOnly = append(aiOnly, t)
			seenIDs[t.ID] = true
		}
	}
	if len(aiOnly) > 0 {
		fmt.Printf("%s%s🤖 DO ZROBIENIA PRZEZ AI (%d):%s\n", CBold, CMagenta, len(aiOnly), CReset)
		for _, t := range aiOnly {
			dueStr := t.DueDateStr
			if dueStr == "" {
				dueStr = "Brak"
			}
			due := fmt.Sprintf("%s[Termin: %s]%s", CDim, dueStr, CReset)
			listBadge := fmt.Sprintf("%s#%s%s", CCyan, t.List, CReset)
			fmt.Printf("  • %s#%s%s %s%s%s %s %s\n", CBold, t.ID, CReset, CBold, t.Name, CReset, listBadge, due)
			fmt.Printf("    🔗 %s%s%s\n", CDim, t.URL, CReset)
		}
		fmt.Println()
	}

	// 4. Other Active Tasks grouped by list
	var primaryActive, refActive []TaskItem
	for _, t := range res.Active {
		if seenIDs[t.ID] || !filterItem(t) {
			continue
		}
		if referenceLists[t.List] {
			refActive = append(refActive, t)
		} else {
			primaryActive = append(primaryActive, t)
		}
	}

	if len(primaryActive) > 0 {
		fmt.Printf("%s%s📁 PROJEKTY & POZOSTAŁE ZADANIA (%d):%s\n", CBold, CCyan, len(primaryActive), CReset)
		byList := make(map[string][]TaskItem)
		for _, t := range primaryActive {
			lname := t.List
			if lname == "" {
				lname = "Zadania"
			}
			byList[lname] = append(byList[lname], t)
		}
		var listNames []string
		for k := range byList {
			listNames = append(listNames, k)
		}
		sort.Strings(listNames)

		for _, lname := range listNames {
			tlist := byList[lname]
			fmt.Printf("  %s📂 %s:%s\n", CBold, lname, CReset)
			limit := 5
			if len(tlist) < limit {
				limit = len(tlist)
			}
			for i := 0; i < limit; i++ {
				t := tlist[i]
				due := ""
				if t.DueDateStr != "" {
					due = fmt.Sprintf(" %s(Termin: %s)%s", CDim, t.DueDateStr, CReset)
				}
				fmt.Printf("    • %s#%s%s %s%s\n", CCyan, t.ID, CReset, t.Name, due)
			}
			if len(tlist) > 5 {
				fmt.Printf("      %s... i %d kolejnych w tej liście%s\n", CDim, len(tlist)-5, CReset)
			}
		}
		fmt.Println()
	}

	// 5. Reference / Someday
	if showAll && len(refActive) > 0 {
		fmt.Printf("%s%s📚 MATERIAŁY REFERENCYJNE & SOMEDAY (%d):%s\n", CBold, CDim, len(refActive), CReset)
		byRef := make(map[string][]TaskItem)
		for _, t := range refActive {
			lname := t.List
			if lname == "" {
				lname = "Inne"
			}
			byRef[lname] = append(byRef[lname], t)
		}
		for rname, rlist := range byRef {
			fmt.Printf("  📂 %s (%d):\n", rname, len(rlist))
			limit := 3
			if len(rlist) < limit {
				limit = len(rlist)
			}
			for i := 0; i < limit; i++ {
				fmt.Printf("    • %s#%s %s%s\n", CDim, rlist[i].ID, rlist[i].Name, CReset)
			}
			if len(rlist) > 3 {
				fmt.Printf("      %s... i %d kolejnych pozycji%s\n", CDim, len(rlist)-3, CReset)
			}
		}
		fmt.Println()
	} else if len(refActive) > 0 {
		fmt.Printf("  %s📚 Listy referencyjne & Someday (%d pozycji).%s\n", CDim, len(refActive), CReset)
		fmt.Printf("  %s   Użyj 'brain tasks --all' aby je wyświetlić.%s\n\n", CDim, CReset)
	}

	// 6. Deferred
	if showAll && len(res.Deferred) > 0 {
		fmt.Printf("%s%s⏳ ODŁOŻONE W CZASIE / SOMEDAY (%d):%s\n", CBold, CYellow, len(res.Deferred), CReset)
		for _, t := range res.Deferred {
			if !filterItem(t) {
				continue
			}
			dateInfo := "przyszłość"
			if t.DueDateStr != "" {
				dateInfo = fmt.Sprintf("do %s", t.DueDateStr)
			}
			fmt.Printf("  • %s#%s%s %s %s[Odłożone %s]%s\n", CDim, t.ID, CReset, t.Name, CYellow, dateInfo, CReset)
			fmt.Printf("    🔗 %s%s%s\n", CDim, t.URL, CReset)
		}
		fmt.Println()
	} else if len(res.Deferred) > 0 {
		fmt.Printf("  %s⏳ %d zadań odłożonych na odległe terminy. Użyj 'brain tasks --all'%s\n\n", CDim, len(res.Deferred), CReset)
	}

	fmt.Printf("%sJak podjąć pracę nad zadaniem:%s\n", CBold, CReset)
	fmt.Printf("  %sbrain session <id_lub_slug>%s   — ładuje zadanie i uruchamia sesję strategiczną L3\n", CBold, CReset)
	fmt.Printf("  %sbrain done <id_lub_slug>%s      — oznacza zadanie w ClickUp jako zakończone\n", CBold, CReset)
	fmt.Printf("  %sKokpit WWW: %s/journal%s\n\n", CDim, cfg.BrainURL, CReset)

	return nil
}

func hasTag(t TaskItem, tag string) bool {
	for _, x := range t.Tags {
		if strings.EqualFold(x, tag) {
			return true
		}
	}
	return false
}
