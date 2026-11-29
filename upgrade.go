package main

import (
	"fmt"
	"os"
)

// CurrentVersion ustawia CI z tagu wydania: -ldflags "-X main.CurrentVersion=<wersja>".
var CurrentVersion = "dev"

// Aktualizacje u klientów (serwer, migracje, agenci, wtyczka, CLI, aplikacja
// mobilna) nie są jeszcze zaimplementowane — plan żyje w prywatnej roadmapie
// operatora (Roadmap 5.9), nie w tym repozytorium.
// Wcześniejsza wersja udawała aktualizację (migawki, „symulacja”, komunikat
// o sukcesie, atrapa manifestu); uczciwy błąd jest lepszy niż fałszywe „gotowe”.
// Świadomie bez linku do prywatnego zadania: to repozytorium publikujemy, a bramka
// `publish/gates.sh` odrzuca bezpośrednie linki do zadań operatora (P0-5).
const upgradePlanRef = "Roadmapa Brain OS, etap 5.9 (dokumentacja operatora)"

func runUpgrade(checkOnly bool, _ string) error {
	fmt.Fprintf(os.Stderr, "%sbrain upgrade: aktualizacje nie są jeszcze zaimplementowane.%s\n", CYellow, CReset)
	fmt.Fprintf(os.Stderr, "Dziś aktualizuje operator: `brain render <klient>` → `rsync build/<klient>/ <host>:brain/` → provisioning.\n")
	fmt.Fprintf(os.Stderr, "Plan (dwie linie wydań, automatyczne aktualizacje): %s\n", upgradePlanRef)
	return fmt.Errorf("niezaimplementowane")
}
