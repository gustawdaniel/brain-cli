# AGENTS.md: brain-cli

Polecenie `brain` (Go, jedna statyczna binarka bez zależności). Działa na stacji
roboczej (laptop) i na hoście instalacji.

## Co gdzie jest

| Plik | Polecenia |
|---|---|
| `main.go` | parsowanie poleceń, `brain help` |
| `status.go` | `brain status`, `brain doctor` |
| `secrets.go` | `brain secrets status|get|set|ensure` (na hoście lokalnie, ze stacji przez SSH) |
| `tasks.go`, `inbox.go`, `done.go`, `session.go`, `projects.go` | praca z GTD |
| `config.go` | konfiguracja z `~/.config/brain/env` (`BRAIN_HOST`, `BRAIN_URL`, …) |
| `infra_*.go` | `brain render/ssh-config/ssh-install`: narzędzia operatora, wymagają szablonów instancji spoza tego repo |

`brain doctor` to pierwsze narzędzie diagnozy dla właściciela instalacji. Każdy nowy
typ problemu, który da się wykryć automatycznie, warto dodać tutaj jako sprawdzenie
z konkretną wskazówką naprawy (polecenie do wpisania), a nie tylko komunikatem „błąd”.

## Budowanie i testy

```bash
go build -o brain . && ./brain doctor
go test ./...
go vet ./...
```

## Zanim cokolwiek zmienisz: diagnoza

Najpierw ustal, czy to błąd w kodzie, czy w konfiguracji instalacji. Większość problemów
to konfiguracja, a tę naprawia się bez PR:

- `brain doctor`: Tailscale, usługi, sekrety (bez wartości), Google Calendar
- `brain status`: czy silnik GTD odpowiada i ma bazę
- `brain secrets status`: które klucze są ustawione
- panel `http://<host>/setup`: stan usług, ClickUp, profil

Instrukcje konfiguracji są w dokumentacji (`../brain-docs`, jeśli używasz
`brain-workspace`): `client-onboarding.md`, `google-calendar.md`, `self-service.md`.
Nie zgaduj ustawień serwera. Jeśli dokumentacja czegoś nie mówi, to też jest błąd
i należy go zgłosić (PR do `brain-docs`).

## Jak wysłać zmianę (Pull Request)

To repozytorium jest **lustrem** monorepo operatora. PR jest przyjmowany do monorepo
(z zachowaniem autorstwa), CI buduje z niego obraz, a serwer właściciela pobiera go
przy aktualizacji. Nie buduj i nie wdrażaj obrazów samodzielnie.

```bash
gh repo fork --remote                  # raz; origin = fork, upstream = oryginał
git fetch upstream && git switch -c <typ>/<krótki-opis> upstream/main
# zmiana + test
git commit -s -m "<typ>(<obszar>): <co i po co>"   # -s = DCO, wymagane
git push -u origin HEAD
gh pr create --repo gustawdaniel/brain-cli --fill
```

- Jeden PR = jedna sprawa. Typy: `fix`, `feat`, `docs`, `test`, `refactor`.
- W opisie PR: objaw, przyczyna, jak sprawdzone (polecenie i wynik).
- Zmiana zachowania widoczna dla użytkownika = aktualizacja `brain-docs` w osobnym PR.
- Nie edytuj `.release-manifest.json` (generuje go wydanie).
- Szablony instancji i provisioning nie są w tym repo. Potrzebna zmiana w nich =
  issue w `gustawdaniel/brain-workspace` z opisem i propozycją.

## Twarde zasady

- **Zero danych instalacji w kodzie.** Imiona, ID list ClickUp, adresy serwera, tokeny
  i klucze należą do plików instalacji (`~/brain/gtd/*.json` na serwerze) i do
  `brain secrets`. Kod czyta je ze zmiennych środowiskowych lub tych plików.
- **Nigdy nie commituj sekretów** (`.env`, JSON konta serwisowego, tokeny).
- **Bez cichych błędów.** Żadnych pustych `except: pass` i żadnego `return []` udającego
  sukces. Błąd ma być widoczny w logu z kontekstem.
- **Zrobione = sprawdzone.** Testy przechodzą, a zmiana jest sprawdzona na działającej
  instalacji, zanim napiszesz, że działa.
