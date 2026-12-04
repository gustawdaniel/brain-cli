package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Site is sites/<name>/site.yaml: everything that differs between installations.
// Secrets never live here: they are generated or entered on the host (brain secrets).
type Site struct {
	Site  string `yaml:"site"`
	Owner string `yaml:"owner"`
	Host struct {
		TailnetName string `yaml:"tailnet_name"`
		Address     string `yaml:"address"` // how to reach the host when not (yet) in the tailnet
		SSHUser     string `yaml:"ssh_user"`
	} `yaml:"host"`
	Network struct {
		Bridge    string `yaml:"bridge"`
		Subnet    string `yaml:"subnet"`
		Gateway   string `yaml:"gateway"`
		DHCPRange string `yaml:"dhcp_range"`
	} `yaml:"network"`
	SSH struct {
		Prefix string   `yaml:"prefix"`
		User   string   `yaml:"user"`
		Keys   []string `yaml:"keys"`
	} `yaml:"ssh"`
	Instances map[string]SiteInstance `yaml:"instances"`

	// App to adres, który wpisuje aplikacja kliencka (mobile/desktop): QR w /setup
	// i pole „Adres serwera”. Pusty = http://<host.tailnet_name> (tailnet właściciela).
	App struct {
		APIURL string `yaml:"api_url"`
		// GeoURL to publiczny adres odbioru telemetrii GPS (relay z białą listą
		// ścieżek). Osobne pole, bo telefon bywa poza tailnetem, a domena odbioru
		// punktów nie musi być tą samą, na której stoi API. Puste = api_url.
		GeoURL string `yaml:"geo_url"`
	} `yaml:"app"`

	dir string
}

// SiteInstance is the per-installation part of an instance; the shared part is
// infra/instances/<name>/instance.yaml.
type SiteInstance struct {
	IP      string            `yaml:"ip"`
	CPU     int               `yaml:"cpu"`
	Memory  string            `yaml:"memory"`
	Volumes map[string]string `yaml:"volumes"` // volume name → size
	Env     map[string]string `yaml:"env"`     // non-secret settings for the instance's services
	// Unmanaged: instancja istnieje na hoście, ale nie ma szablonu w infra/instances/
	// (np. przeniesiona ręcznie z poprzedniego hosta). Render jej nie generuje; jej IP
	// służy tylko trasom w innych instancjach i wpisom ssh_config.
	Unmanaged bool `yaml:"unmanaged"`
}

// InstanceDef is infra/instances/<name>/instance.yaml.
type InstanceDef struct {
	Image   string            `yaml:"image"`
	Volumes map[string]string `yaml:"volumes"` // volume name → mount path
	Proxies map[string]Proxy  `yaml:"proxies"` // device name → host port forwarded into the instance
	Sources []string          `yaml:"sources"` // repo dirs packed into sources.tar.gz for the instance to build
	Config  map[string]string `yaml:"config"`  // incus config keys applied at creation, e.g. security.nesting
	Files   []string          `yaml:"files"`
}

// Proxy forwards a TCP port of the host into the instance (Incus proxy device).
type Proxy struct {
	Listen  string `yaml:"listen"`  // on the host, e.g. tcp:0.0.0.0:4318
	Connect string `yaml:"connect"` // inside the instance, e.g. tcp:127.0.0.1:4318
}

func loadSite(root, name string) (*Site, error) {
	dir := filepath.Join(root, "sites", name)
	raw, err := os.ReadFile(filepath.Join(dir, "site.yaml"))
	if err != nil {
		return nil, err
	}
	var s Site
	if err := yaml.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("%s/site.yaml: %w", dir, err)
	}
	if s.Site != name {
		return nil, fmt.Errorf("%s/site.yaml: site is %q, expected %q", dir, s.Site, name)
	}
	s.dir = dir
	return &s, nil
}

// HostAddress is where SSH reaches the host: host.address, else its tailnet name.
func (s *Site) HostAddress() string {
	if s.Host.Address != "" {
		return s.Host.Address
	}
	return s.Host.TailnetName
}

// InstanceNames returns the site's instances in a stable order.
func (s *Site) InstanceNames() []string {
	names := make([]string, 0, len(s.Instances))
	for n := range s.Instances {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func loadInstanceDef(root, name string) (*InstanceDef, error) {
	raw, err := os.ReadFile(filepath.Join(root, "infra", "instances", name, "instance.yaml"))
	if err != nil {
		return nil, err
	}
	var d InstanceDef
	return &d, yaml.Unmarshal(raw, &d)
}

// adminKeys returns the public keys listed in ssh.keys: either a key written
// inline ("ssh-ed25519 AAAA… comment"), which renders the same on every
// workstation, or a path to a .pub file (~ expanded).
func (s *Site) adminKeys() ([]string, error) {
	home, _ := os.UserHomeDir()
	var keys []string
	for _, k := range s.SSH.Keys {
		if strings.HasPrefix(k, "ssh-") || strings.HasPrefix(k, "ecdsa-") {
			keys = append(keys, strings.TrimSpace(k))
			continue
		}
		if strings.HasPrefix(k, "~/") {
			k = filepath.Join(home, k[2:])
		}
		raw, err := os.ReadFile(k)
		if err != nil {
			return nil, err
		}
		keys = append(keys, strings.TrimSpace(string(raw)))
	}
	return keys, nil
}

// AppAPIURL is the base address a client app (mobile/desktop) talks to: the
// public API domain when the installation has one, otherwise the owner's tailnet
// name. It never exposes the operator's deployment address.
func (s *Site) AppAPIURL() string {
	if u := strings.TrimSpace(s.App.APIURL); u != "" {
		return u
	}
	return "http://" + s.ClientAddress()
}

// AppGeoURL is where phones send GPS points. Falls back to AppAPIURL, so an
// installation that has one public domain doesn't have to repeat it.
func (s *Site) AppGeoURL() string {
	if u := strings.TrimSpace(s.App.GeoURL); u != "" {
		return u
	}
	return s.AppAPIURL()
}
