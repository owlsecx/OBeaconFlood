package main

import (
	"path/filepath"
	"strconv"
	"strings"
)

const (
	appName    = "OBeaconFlood"
	appVersion = "1.0.1"
	appAuthor  = "khaled.s.haddad"
	appWebsite = "owlsec.org"
	appTagline = "Rogue Beacon / SSID Frame Lab"
	appModules = "Analyze Capture │ Generate Lab Pcap │ Demo"
	bannerWord = "OBEACON"
)

type Config struct {
	Rows       int    `json:"table_rows"`
	SaveDir    string `json:"save_dir"`
	Clipboard  bool   `json:"clipboard"`
	MaxHistory int    `json:"max_history"`
	UTC        bool   `json:"utc_timestamps"`
}

func defaultConfig() Config {
	return Config{Rows: 100, SaveDir: filepath.Join(homeDir, "Documents"), Clipboard: true, MaxHistory: 500}
}

func (c *Config) sanitize() { c.Rows = max(10, min(c.Rows, 5000)) }

func toolSettings() []setting {
	return []setting{
		{"Rows in tables", func() string { return strconv.Itoa(CFG.Rows) }, func() {
			CFG.Rows = askInt("Rows in tables", CFG.Rows, 10, 5000)
		}},
	}
}

func convert(rep *engReport, op, target string) *Report {
	r := newReport(op, target)
	for _, k := range summaryKeys(rep.Summary) {
		r.Add(strings.ReplaceAll(k, "_", " "), rep.Summary[k])
	}
	for _, f := range rep.Findings {
		r.AddFinding(Finding{
			ID: f.ID, Severity: strings.ToUpper(f.Severity), Title: f.Title,
			Subject: f.Entity, Description: f.Detail, Remediation: f.Remediation, ATTCK: f.MITRE,
		})
	}
	if strings.TrimSpace(rep.TextBody) != "" {
		r.Body = rep.TextBody
	}
	r.Note("Offline analysis of a stored capture — OBeaconFlood transmits no frames.")
	return r
}
