package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type ProjectsConfig struct {
	Projects map[string]ProjectDef `yaml:"projects" json:"projects"`
}

type ProjectDef struct {
	Name    string            `yaml:"name" json:"name"`
	Type    string            `yaml:"type" json:"type"`
	Aliases []string          `yaml:"aliases" json:"aliases"`
	ClickUp struct {
		Space  string `yaml:"space" json:"space"`
		Folder string `yaml:"folder" json:"folder"`
		ListID string `yaml:"list_id" json:"list_id"`
	} `yaml:"clickup" json:"clickup"`
	Repos   map[string]string `yaml:"repos" json:"repos"`
	DocPath string            `yaml:"doc_path" json:"doc_path"`
}

func loadProjectsRegistry() map[string]ProjectDef {
	var candidates []string
	if cfg.RepoRoot != "" {
		candidates = append(candidates, filepath.Join(cfg.RepoRoot, "config", "projects.yaml"))
	}
	home, err := os.UserHomeDir()
	if err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".config", "brain", "projects.yaml"),
			filepath.Join(home, "brain", "projects.yaml"),
		)
	}
	candidates = append(candidates,
		"/brain/projects.yaml",
		"/var/lib/brain/projects.yaml",
	)
	// Na hoście Incus plik leży w rootfs instancji apps, w domu użytkownika instalacji.
	if u := os.Getenv("BRAIN_INSTANCE_USER"); u != "" {
		candidates = append(candidates, "/var/lib/incus/storage-pools/default/containers/apps/rootfs/home/"+u+"/brain/projects.yaml")
	} else if u := os.Getenv("USER"); u != "" {
		candidates = append(candidates, "/var/lib/incus/storage-pools/default/containers/apps/rootfs/home/"+u+"/brain/projects.yaml")
	}

	for _, p := range candidates {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var root ProjectsConfig
		if err := yaml.Unmarshal(b, &root); err == nil && len(root.Projects) > 0 {
			return root.Projects
		}
	}

	// Remote API fallback via Brain OS GTD Engine (/api/v1/projects)
	var apiResp struct {
		Projects map[string]ProjectDef `json:"projects"`
	}
	if err := fetchAPI("/api/v1/projects", "GET", nil, &apiResp); err == nil && len(apiResp.Projects) > 0 {
		return apiResp.Projects
	}

	return nil
}

func findProject(slugOrAlias string) (string, *ProjectDef, string) {
	projects := loadProjectsRegistry()
	if len(projects) == 0 || slugOrAlias == "" {
		return "", nil, ""
	}
	q := strings.ToLower(strings.TrimSpace(slugOrAlias))
	var component string
	if strings.Contains(q, ":") {
		parts := strings.SplitN(q, ":", 2)
		q = parts[0]
		component = parts[1]
	}

	if p, ok := projects[q]; ok {
		return q, &p, component
	}

	for s, p := range projects {
		if strings.ToLower(p.Name) == q {
			return s, &p, component
		}
		for _, a := range p.Aliases {
			if strings.ToLower(a) == q {
				return s, &p, component
			}
		}
	}
	return "", nil, ""
}

func runProjects(filter ...string) error {
	projects := loadProjectsRegistry()
	if len(projects) == 0 {
		fmt.Printf("%sBrak zdefiniowanych projektów w rejestrze (sprawdzono config/projects.yaml, ~/brain/projects.yaml oraz API Brain OS).%s\n", CYellow, CReset)
		return nil
	}

	q := ""
	if len(filter) > 0 {
		q = strings.ToLower(strings.TrimSpace(filter[0]))
	}

	var slugs []string
	for s, p := range projects {
		if q != "" {
			match := strings.Contains(strings.ToLower(s), q) || strings.Contains(strings.ToLower(p.Name), q)
			if !match {
				for _, a := range p.Aliases {
					if strings.Contains(strings.ToLower(a), q) {
						match = true
						break
					}
				}
			}
			if !match {
				continue
			}
		}
		slugs = append(slugs, s)
	}

	if len(slugs) == 0 {
		fmt.Printf("%sNie znaleziono projektu pasującego do: %q%s\n", CYellow, q, CReset)
		return nil
	}

	sort.Strings(slugs)

	fmt.Printf("\n%s%s🗂️  AKTYWNE PROJEKTY SYSTEMU (BRAIN OS GTD):%s\n\n", CBold, CCyan, CReset)

	for _, slug := range slugs {
		p := projects[slug]
		name := p.Name
		if name == "" {
			name = slug
		}
		pType := strings.ToUpper(p.Type)
		if pType == "" {
			pType = "PROJECT"
		}
		typeColor := CYellow
		if pType == "UMBRELLA" || pType == "SYSTEM" {
			typeColor = CMagenta
		} else if pType == "CODE" {
			typeColor = CGreen
		}

		fmt.Printf("  %s[%-8s]%s %s%s%s (%s#%s%s)\n", typeColor, pType, CReset, CBold, name, CReset, CCyan, slug, CReset)

		if len(p.Repos) > 0 {
			fmt.Printf("     💻 Repozytoria:\n")
			var roles []string
			for r := range p.Repos {
				roles = append(roles, r)
			}
			sort.Strings(roles)
			for _, r := range roles {
				fmt.Printf("        • %s%-10s%s: %s\n", CBold, r, CReset, p.Repos[r])
			}
		}

		if p.DocPath != "" {
			fmt.Printf("     📚 Dokumentacja: %s\n", p.DocPath)
		}

		listInfo := p.ClickUp.ListID
		if listInfo == "" {
			listInfo = "Brak"
		}
		if p.ClickUp.Folder != "" {
			listInfo = fmt.Sprintf("%s / %s", p.ClickUp.Folder, listInfo)
		}
		if p.ClickUp.Space != "" {
			listInfo = fmt.Sprintf("%s -> %s", p.ClickUp.Space, listInfo)
		}
		fmt.Printf("     📋 %sLista ClickUp: %s%s\n", CDim, listInfo, CReset)

		if len(p.Aliases) > 0 {
			fmt.Printf("     🗣️  %sAliasy głosowe: %s%s\n", CDim, strings.Join(p.Aliases, ", "), CReset)
		}
		fmt.Println()
	}

	fmt.Printf("Aby rozpocząć pracę nad projektem: %sbrain session <slug>%s\n\n", CBold, CReset)
	return nil
}
