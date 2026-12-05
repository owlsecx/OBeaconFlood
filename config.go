package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	homeDir     = userHome()
	configFile  = filepath.Join(homeDir, "."+strings.ToLower(appName)+".json")
	historyFile = filepath.Join(homeDir, "."+strings.ToLower(appName)+"_history.json")
	CFG         = defaultConfig()
)

func userHome() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}

func loadConfig() {
	CFG = defaultConfig()
	if data, err := os.ReadFile(configFile); err == nil {
		_ = json.Unmarshal(data, &CFG)
	}
	CFG.sanitize()
	if CFG.MaxHistory < 10 {
		CFG.MaxHistory = 500
	}
	if strings.TrimSpace(CFG.SaveDir) == "" {
		CFG.SaveDir = filepath.Join(homeDir, "Documents")
	}
}

func saveConfig() error {
	data, _ := json.MarshalIndent(CFG, "", "  ")
	return os.WriteFile(configFile, data, 0o600)
}

type HistoryEntry struct {
	Timestamp string `json:"timestamp"`
	Operation string `json:"operation"`
	Target    string `json:"target"`
	Result    string `json:"result"`
}

func readHistory() []HistoryEntry {
	var h []HistoryEntry
	if data, err := os.ReadFile(historyFile); err == nil {
		_ = json.Unmarshal(data, &h)
	}
	return h
}

func logResult(op, target, result string) {
	h := append(readHistory(), HistoryEntry{Timestamp: stamp(), Operation: op,
		Target: trunc(stripANSI(target), 200), Result: trunc(stripANSI(result), 200)})
	if len(h) > CFG.MaxHistory {
		h = h[len(h)-CFG.MaxHistory:]
	}
	if data, err := json.MarshalIndent(h, "", "  "); err == nil {
		_ = os.WriteFile(historyFile, data, 0o600)
	}
}

func showHistory(ctx context.Context) {
	printHeader("Operation History")
	h := readHistory()
	if len(h) == 0 {
		infoMsg("History is empty.")
		return
	}
	fmt.Println()
	f := strings.ToLower(ask("Filter by keyword (Enter to skip)"))
	if f != "" {
		var out []HistoryEntry
		for _, e := range h {
			if strings.Contains(strings.ToLower(e.Operation+" "+e.Target+" "+e.Result), f) {
				out = append(out, e)
			}
		}
		h = out
	}
	if len(h) == 0 {
		warnMsg("No matching records.")
		return
	}
	section(fmt.Sprintf("Records — %d total (last 40 shown)", len(h)))
	start := max(0, len(h)-40)
	var rows [][]string
	for i, e := range h[start:] {
		rows = append(rows, []string{strconv.Itoa(i + 1), e.Timestamp, trunc(e.Operation, 22), trunc(e.Target, 24), trunc(e.Result, 24)})
	}
	table([]string{"#", "Timestamp", "Operation", "Target", "Result"}, rows, []string{cDim, cWhite, cCyan, cDim, cGreen})
	fmt.Println()
	fmt.Print(color("  [»] Clear history? [y/N]: ", cRed))
	if strings.ToLower(strings.TrimSpace(readLine(ctx))) == "y" {
		if err := os.WriteFile(historyFile, []byte("[]"), 0o600); err != nil {
			errMsg("Could not clear: " + err.Error())
		} else {
			okMsg("History cleared.")
		}
	}
}

type Metric struct {
	Name  string   `json:"name"`
	Value string   `json:"value"`
	Raw   *float64 `json:"raw,omitempty"`
	Unit  string   `json:"unit,omitempty"`
	hl    bool
}

type Report struct {
	Tool      string     `json:"tool"`
	Version   string     `json:"version"`
	Test      string     `json:"operation"`
	Target    string     `json:"target,omitempty"`
	Timestamp string     `json:"timestamp"`
	Metrics   []Metric   `json:"metrics"`
	Headers   []string   `json:"table_headers,omitempty"`
	Rows      [][]string `json:"table_rows,omitempty"`
	Body      string     `json:"output,omitempty"`
	Notes     []string   `json:"notes,omitempty"`
	Grade     string     `json:"grade,omitempty"`
	Findings  []Finding  `json:"findings,omitempty"`
	// Copy is what "copy to clipboard" places (defaults to the text report).
	Copy string `json:"-"`
	// SkipPrint suppresses the result tables when the module already showed them.
	SkipPrint bool `json:"-"`
	colorRows [][]string
	exitCode  int // CLI exit status (e.g. 1 when a verification fails)
}

func newReport(test, target string) *Report {
	return &Report{Tool: appName, Version: appVersion, Test: test, Target: target, Timestamp: stamp()}
}

func (r *Report) Add(name, value string) {
	r.Metrics = append(r.Metrics, Metric{Name: name, Value: value})
}

func (r *Report) AddHL(name, value string) {
	r.Metrics = append(r.Metrics, Metric{Name: name, Value: value, hl: true})
}

func (r *Report) AddRaw(name, value string, raw float64, unit string, hl bool) {
	if math.IsNaN(raw) || math.IsInf(raw, 0) {
		raw = 0
	}
	v := raw
	r.Metrics = append(r.Metrics, Metric{Name: name, Value: value, Raw: &v, Unit: unit, hl: hl})
}

func (r *Report) Note(s string) { r.Notes = append(r.Notes, s) }

func (r *Report) SetTable(headers []string, rows [][]string) {
	r.Headers = headers
	r.Rows = make([][]string, len(rows))
	for i, row := range rows {
		r.Rows[i] = make([]string, len(row))
		for j, c := range row {
			r.Rows[i][j] = stripANSI(c)
		}
	}
	r.colorRows = rows
}

const (
	SevCritical = "CRITICAL"
	SevHigh     = "HIGH"
	SevMedium   = "MEDIUM"
	SevLow      = "LOW"
	SevInfo     = "INFO"
)

type Finding struct {
	ID          string   `json:"id,omitempty"`
	Severity    string   `json:"severity"`
	Title       string   `json:"title"`
	Subject     string   `json:"subject,omitempty"`
	Description string   `json:"description,omitempty"`
	Evidence    string   `json:"evidence,omitempty"`
	ATTCK       []string `json:"attack,omitempty"`
	CWE         string   `json:"cwe,omitempty"`
	Remediation string   `json:"remediation,omitempty"`
	Reference   string   `json:"reference,omitempty"`
}

func sevRank(s string) int {
	return map[string]int{SevCritical: 5, SevHigh: 4, SevMedium: 3, SevLow: 2, SevInfo: 1}[strings.ToUpper(s)]
}

func sevColor(s string) string {
	switch strings.ToUpper(s) {
	case SevCritical:
		return cRed + cBold
	case SevHigh:
		return cRed
	case SevMedium:
		return cOrange
	case SevLow:
		return cYellow
	}
	return cGreen
}

func (r *Report) AddFinding(f Finding) {
	f.Severity = strings.ToUpper(strings.TrimSpace(f.Severity))
	if sevRank(f.Severity) == 0 {
		f.Severity = SevInfo
	}
	r.Findings = append(r.Findings, f)
}

// SortFindings orders findings by severity (highest first), keeping input order otherwise.
func (r *Report) SortFindings() {
	sort.SliceStable(r.Findings, func(i, j int) bool { return sevRank(r.Findings[i].Severity) > sevRank(r.Findings[j].Severity) })
}

func severityCounts(fs []Finding) map[string]int {
	c := map[string]int{}
	for _, f := range fs {
		c[f.Severity]++
	}
	return c
}

// postureGrade maps a finding set to A+ … F.
func postureGrade(fs []Finding) string {
	c := severityCounts(fs)
	switch {
	case c[SevCritical] >= 3:
		return "F"
	case c[SevCritical] > 0:
		return "E"
	case c[SevHigh] >= 3:
		return "D"
	case c[SevHigh] > 0, c[SevMedium] >= 3:
		return "C"
	case c[SevMedium] > 0:
		return "B"
	case c[SevLow] > 0:
		return "A"
	}
	return "A+"
}

func gradeColor(g string) string {
	switch g {
	case "A+", "A":
		return cGreen + cBold
	case "B":
		return cGreen
	case "C":
		return cYellow
	case "D", "E":
		return cRed
	}
	return cRed + cBold
}

// Finalize sorts findings and records the posture grade.
func (r *Report) Finalize() {
	if len(r.Findings) == 0 {
		return
	}
	r.SortFindings()
	r.Grade = postureGrade(r.Findings)
}

func countsLine(fs []Finding) string {
	c := severityCounts(fs)
	var parts []string
	for _, s := range []string{SevCritical, SevHigh, SevMedium, SevLow, SevInfo} {
		if c[s] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c[s], strings.ToLower(s)))
		}
	}
	return strings.Join(parts, " · ")
}

func (r *Report) printFindings() {
	r.Finalize()
	section(fmt.Sprintf("Findings — %d  ·  grade %s", len(r.Findings), color(r.Grade, gradeColor(r.Grade))))
	var rows [][]string
	for i, f := range r.Findings {
		if i >= 200 {
			break
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), color(f.Severity, sevColor(f.Severity)), trunc(f.Title, 52),
			trunc(f.Subject, 28), trunc(strings.Join(f.ATTCK, ","), 18)})
	}
	table([]string{"#", "Severity", "Finding", "Subject", "ATT&CK"}, rows, nil)
	if len(r.Findings) > 200 {
		hintMsg(fmt.Sprintf("%d more findings in the saved report.", len(r.Findings)-200))
	}
	shown := 0
	for i, f := range r.Findings {
		if sevRank(f.Severity) < 3 || shown >= 12 || (f.Description == "" && f.Evidence == "" && f.Remediation == "") {
			continue
		}
		shown++
		fmt.Printf("\n  %s %s\n", color(fmt.Sprintf("[%d] %s", i+1, f.Severity), sevColor(f.Severity)), color(f.Title, cWhite+cBold))
		if f.Description != "" {
			fmt.Println(color("      ↳ ", cDim) + color(f.Description, cWhite))
		}
		if f.Evidence != "" {
			fmt.Println(color("      ↳ evidence: ", cDim) + color(trunc(f.Evidence, 160), cCyan))
		}
		if f.Remediation != "" {
			fmt.Println(color("      ↳ fix: ", cDim) + color(f.Remediation, cGreen))
		}
	}
}

func (r *Report) findingsText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\nFindings (%d) — grade %s — %s\n", len(r.Findings), r.Grade, countsLine(r.Findings))
	for i, f := range r.Findings {
		fmt.Fprintf(&b, "\n[%d] %-8s %s\n", i+1, f.Severity, f.Title)
		for _, kvp := range [][2]string{{"Subject", f.Subject}, {"Detail", f.Description}, {"Evidence", f.Evidence},
			{"ATT&CK", strings.Join(f.ATTCK, ", ")}, {"CWE", f.CWE}, {"Fix", f.Remediation}, {"Ref", f.Reference}} {
			if kvp[1] != "" {
				fmt.Fprintf(&b, "    %-9s %s\n", kvp[0]+":", stripANSI(kvp[1]))
			}
		}
	}
	return b.String()
}

func mdEsc(s string) string {
	return strings.NewReplacer("|", `\|`, "\n", " ", "`", "'").Replace(stripANSI(s))
}

// Markdown renders the report as a Markdown document.
func (r *Report) Markdown() string {
	r.Finalize()
	var b strings.Builder
	fmt.Fprintf(&b, "# %s — %s\n\n", appName, r.Test)
	fmt.Fprintf(&b, "*%s v%s · %s · %s*\n\n", appName, appVersion, r.Timestamp, appWebsite)
	if r.Target != "" {
		fmt.Fprintf(&b, "**Target:** `%s`\n\n", mdEsc(r.Target))
	}
	if len(r.Metrics) > 0 {
		b.WriteString("| Metric | Value |\n|---|---|\n")
		for _, m := range r.Metrics {
			fmt.Fprintf(&b, "| %s | %s |\n", mdEsc(m.Name), mdEsc(m.Value))
		}
		b.WriteString("\n")
	}
	if len(r.Findings) > 0 {
		fmt.Fprintf(&b, "## Findings — grade %s\n\n%s\n\n", r.Grade, countsLine(r.Findings))
		b.WriteString("| # | Severity | Finding | Subject | ATT&CK |\n|---|---|---|---|---|\n")
		for i, f := range r.Findings {
			fmt.Fprintf(&b, "| %d | %s | %s | %s | %s |\n", i+1, f.Severity, mdEsc(f.Title), mdEsc(f.Subject), strings.Join(f.ATTCK, ", "))
		}
		b.WriteString("\n")
		for i, f := range r.Findings {
			if f.Description == "" && f.Remediation == "" && f.Evidence == "" {
				continue
			}
			fmt.Fprintf(&b, "### %d. [%s] %s\n\n", i+1, f.Severity, mdEsc(f.Title))
			if f.Description != "" {
				fmt.Fprintf(&b, "%s\n\n", stripANSI(f.Description))
			}
			if f.Evidence != "" {
				fmt.Fprintf(&b, "- **Evidence:** `%s`\n", mdEsc(f.Evidence))
			}
			if f.Remediation != "" {
				fmt.Fprintf(&b, "- **Fix:** %s\n", stripANSI(f.Remediation))
			}
			if f.Reference != "" {
				fmt.Fprintf(&b, "- **Reference:** %s\n", f.Reference)
			}
			b.WriteString("\n")
		}
	}
	if len(r.Headers) > 0 {
		b.WriteString("## Details\n\n| " + strings.Join(r.Headers, " | ") + " |\n|" + strings.Repeat("---|", len(r.Headers)) + "\n")
		for _, row := range r.Rows {
			cells := make([]string, len(r.Headers))
			for i := range cells {
				if i < len(row) {
					cells[i] = mdEsc(row[i])
				}
			}
			b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		}
		b.WriteString("\n")
	}
	if r.Body != "" {
		b.WriteString("## Output\n\n```\n" + stripANSI(r.Body) + "\n```\n\n")
	}
	for _, n := range r.Notes {
		b.WriteString("> " + stripANSI(n) + "\n")
	}
	return b.String()
}

// CSV exports findings (or the details table when there are none).
func (r *Report) CSV() string {
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	if len(r.Findings) > 0 {
		w.Write([]string{"severity", "id", "title", "subject", "description", "evidence", "attack", "cwe", "remediation"})
		for _, f := range r.Findings {
			w.Write([]string{f.Severity, f.ID, f.Title, stripANSI(f.Subject), stripANSI(f.Description), stripANSI(f.Evidence),
				strings.Join(f.ATTCK, ";"), f.CWE, stripANSI(f.Remediation)})
		}
	} else if len(r.Headers) > 0 {
		w.Write(r.Headers)
		for _, row := range r.Rows {
			w.Write(row)
		}
	} else {
		w.Write([]string{"metric", "value"})
		for _, m := range r.Metrics {
			w.Write([]string{m.Name, stripANSI(m.Value)})
		}
	}
	w.Flush()
	return buf.String()
}

// SARIF exports findings as SARIF 2.1.0 for code-scanning dashboards.
func (r *Report) SARIF() string {
	level := func(s string) string {
		switch s {
		case SevCritical, SevHigh:
			return "error"
		case SevMedium:
			return "warning"
		}
		return "note"
	}
	type msg struct {
		Text string `json:"text"`
	}
	var rules []map[string]any
	var results []map[string]any
	seen := map[string]bool{}
	for i, f := range r.Findings {
		id := f.ID
		if id == "" {
			id = fmt.Sprintf("%s-%03d", strings.ToUpper(appName), i+1)
		}
		if !seen[id] {
			seen[id] = true
			rule := map[string]any{"id": id, "name": f.Title, "shortDescription": msg{f.Title},
				"properties": map[string]any{"severity": f.Severity, "tags": f.ATTCK}}
			if f.Remediation != "" {
				rule["help"] = msg{stripANSI(f.Remediation)}
			}
			rules = append(rules, rule)
		}
		text := f.Title
		if f.Description != "" {
			text += " — " + stripANSI(f.Description)
		}
		loc := stripANSI(f.Subject)
		if loc == "" {
			loc = stripANSI(r.Target)
		}
		results = append(results, map[string]any{"ruleId": id, "level": level(f.Severity), "message": msg{text},
			"locations": []any{map[string]any{"physicalLocation": map[string]any{"artifactLocation": map[string]any{"uri": loc}}}}})
	}
	doc := map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json", "version": "2.1.0",
		"runs": []any{map[string]any{
			"tool":    map[string]any{"driver": map[string]any{"name": appName, "version": appVersion, "informationUri": "https://" + appWebsite, "rules": rules}},
			"results": results,
		}},
	}
	data, _ := json.MarshalIndent(doc, "", "  ")
	return string(data)
}

// export renders the report in a named format (txt, json, md, csv, sarif).
func (r *Report) export(format string) string {
	switch format {
	case "json":
		return r.JSON()
	case "md":
		return r.Markdown()
	case "csv":
		return r.CSV()
	case "sarif":
		return r.SARIF()
	}
	return r.Text()
}

func formatFromExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		return "json"
	case ".md", ".markdown":
		return "md"
	case ".csv":
		return "csv"
	case ".sarif":
		return "sarif"
	}
	return "txt"
}

func (r *Report) Summary() string {
	var parts []string
	if r.Grade != "" {
		parts = append(parts, "grade "+r.Grade)
	}
	for _, m := range r.Metrics {
		if m.hl {
			parts = append(parts, stripANSI(m.Value))
		}
	}
	if len(parts) == 0 && len(r.Metrics) > 0 {
		parts = append(parts, stripANSI(r.Metrics[0].Value))
	}
	return strings.Join(parts, " / ")
}

func (r *Report) Slug() string {
	s := regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(r.Test), "_")
	return strings.Trim(s, "_")
}

func (r *Report) Text() string {
	var b strings.Builder
	line := strings.Repeat("=", 64)
	fmt.Fprintf(&b, "%s\n %s v%s — %s\n %s\n%s\n", line, appName, appVersion, r.Test, appWebsite, line)
	fmt.Fprintf(&b, "Timestamp : %s\n", r.Timestamp)
	if r.Target != "" {
		fmt.Fprintf(&b, "Target    : %s\n", stripANSI(r.Target))
	}
	if len(r.Metrics) > 0 {
		b.WriteString("\n")
		w := 0
		for _, m := range r.Metrics {
			w = max(w, utf8.RuneCountInString(m.Name))
		}
		for _, m := range r.Metrics {
			fmt.Fprintf(&b, "  %s : %s\n", padRight(m.Name, w), stripANSI(m.Value))
		}
	}
	if len(r.Findings) > 0 {
		r.Finalize()
		b.WriteString(r.findingsText())
	}
	if len(r.Headers) > 0 {
		b.WriteString("\n")
		widths := make([]int, len(r.Headers))
		for i, h := range r.Headers {
			widths[i] = utf8.RuneCountInString(h)
		}
		for _, row := range r.Rows {
			for i, c := range row {
				if i < len(widths) {
					widths[i] = max(widths[i], utf8.RuneCountInString(c))
				}
			}
		}
		cells := make([]string, len(r.Headers))
		for i, h := range r.Headers {
			cells[i] = padRight(h, widths[i])
		}
		b.WriteString("  " + strings.TrimRight(strings.Join(cells, " | "), " ") + "\n")
		for i := range cells {
			cells[i] = strings.Repeat("-", widths[i])
		}
		b.WriteString("  " + strings.Join(cells, "-+-") + "\n")
		for _, row := range r.Rows {
			for i := range cells {
				v := ""
				if i < len(row) {
					v = row[i]
				}
				cells[i] = padRight(v, widths[i])
			}
			b.WriteString("  " + strings.TrimRight(strings.Join(cells, " | "), " ") + "\n")
		}
	}
	if r.Body != "" {
		b.WriteString("\n" + stripANSI(r.Body))
		if !strings.HasSuffix(r.Body, "\n") {
			b.WriteString("\n")
		}
	}
	if len(r.Notes) > 0 {
		b.WriteString("\nNotes:\n")
		for _, n := range r.Notes {
			b.WriteString("  - " + stripANSI(n) + "\n")
		}
	}
	return b.String()
}

func (r *Report) JSON() string {
	r.Finalize()
	c := *r
	c.Metrics = make([]Metric, len(r.Metrics))
	for i, m := range r.Metrics {
		m.Value = stripANSI(m.Value)
		c.Metrics[i] = m
	}
	c.Target = stripANSI(c.Target)
	c.Body = stripANSI(c.Body)
	data, _ := json.MarshalIndent(c, "", "  ")
	return string(data)
}

func (r *Report) Print() {
	if len(r.Metrics) > 0 {
		section("Results — " + r.Test)
		var rows [][]string
		for _, m := range r.Metrics {
			v := m.Value
			if m.hl {
				v = color(stripANSI(v), cGreen+cBold)
			}
			rows = append(rows, []string{m.Name, v})
		}
		table([]string{"Metric", "Value"}, rows, []string{cCyan, cWhite})
	}
	if len(r.Findings) > 0 {
		r.printFindings()
	}
	if len(r.Headers) > 0 {
		section("Details")
		rows := r.colorRows
		if rows == nil {
			rows = r.Rows
		}
		table(r.Headers, rows, nil)
	}
	if r.Body != "" {
		section("Output")
		resultBlock(r.Body, 6000)
	}
	if len(r.Notes) > 0 {
		fmt.Println()
		for _, n := range r.Notes {
			hintMsg(n)
		}
	}
}

// finishReport prints the report and offers history/save/clipboard.
func finishReport(r *Report) {
	if r == nil {
		return
	}
	if currentCtx().Err() != nil {
		freshCtx()
	}
	if !r.SkipPrint {
		r.Print()
	}
	logResult(r.Test, r.Target, r.Summary())
	offerSaveReport(r)
	cp := r.Copy
	if cp == "" {
		cp = r.Text()
	}
	offerClipboard(cp)
}

func offerSaveReport(r *Report) {
	fmt.Println()
	if !askYN("Save report to file?", false) {
		return
	}
	fmt.Println()
	opts := [][2]string{{"1", "Text      (.txt)"}, {"2", "JSON      (.json)"}, {"3", "Markdown  (.md)"}, {"4", "CSV       (.csv)"}}
	if len(r.Findings) > 0 {
		opts = append(opts, [2]string{"5", "SARIF 2.1 (.sarif) — for code-scanning dashboards"})
	}
	format := map[string]string{"1": "txt", "2": "json", "3": "md", "4": "csv", "5": "sarif"}[menuChoice(opts, "Format")]
	saveToLocation([]byte(r.export(format)), strings.ToLower(appName)+"_"+r.Slug()+"_"+time.Now().Format("20060102_150405")+"."+format)
}

// saveToLocation lets the user pick where content is written (OWL save flow).
func saveToLocation(content []byte, defaultName string) string {
	fmt.Println()
	fmt.Println(color("  ┌─ Save Location", cYellow+cBold))
	cwd, _ := os.Getwd()
	fmt.Printf("  %s %s  %s\n", color("[1]", cGreen), color("Default directory", cWhite), color("("+CFG.SaveDir+")", cDim))
	fmt.Printf("  %s %s  %s\n", color("[2]", cGreen), color("Current directory", cWhite), color("("+cwd+")", cDim))
	fmt.Printf("  %s %s     %s\n", color("[3]", cGreen), color("Home directory", cWhite), color("("+homeDir+")", cDim))
	fmt.Printf("  %s %s        %s\n", color("[4]", cGreen), color("Custom path", cWhite), color("(enter full path)", cDim))
	fmt.Println()
	var base string
	switch askDefault("Choose location", "1") {
	case "1":
		base = CFG.SaveDir
	case "2":
		base = cwd
	case "3":
		base = homeDir
	case "4":
		custom := cleanPath(ask("Full save path (file or directory)"))
		if custom == "" {
			errMsg("No path entered.")
			return ""
		}
		if st, err := os.Stat(custom); (err == nil && st.IsDir()) || filepath.Ext(custom) == "" {
			base = custom
		} else {
			if !confirmOverwrite(custom) {
				return ""
			}
			return writeOut(custom, content)
		}
	default:
		warnMsg("Invalid choice — using default directory.")
		base = CFG.SaveDir
	}
	name := askDefault("Filename", defaultName)
	target := filepath.Join(expandHome(base), name)
	if !confirmOverwrite(target) {
		return ""
	}
	return writeOut(target, content)
}

func confirmOverwrite(target string) bool {
	if _, err := os.Stat(target); err == nil {
		fmt.Print(color("  [!] File exists: "+target+". Overwrite? [y/N]: ", cOrange))
		if strings.ToLower(strings.TrimSpace(readLine(currentCtx()))) != "y" {
			infoMsg("Save cancelled.")
			return false
		}
	}
	return true
}

func writeOut(target string, content []byte) string {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		errMsg("Cannot create directory: " + err.Error())
		return ""
	}
	if err := os.WriteFile(target, content, 0o644); err != nil {
		if errors.Is(err, os.ErrPermission) {
			errMsg("Permission denied: " + target)
		} else {
			errMsg("Save failed: " + err.Error())
		}
		return ""
	}
	abs, _ := filepath.Abs(target)
	okMsg("Saved → " + color(abs, cCyan))
	if st, err := os.Stat(target); err == nil {
		infoMsg(fmt.Sprintf("Size: %s bytes", groupDigits(st.Size())))
	}
	return abs
}

func offerClipboard(text string) {
	if !CFG.Clipboard {
		return
	}
	if !askYN("Copy to clipboard?", false) {
		return
	}
	if err := copyToClipboard(text); err != nil {
		errMsg("Clipboard unavailable: " + err.Error())
		return
	}
	okMsg("Copied to clipboard.")
}

func copyToClipboard(text string) error {
	var cands [][]string
	switch runtime.GOOS {
	case "darwin":
		cands = [][]string{{"pbcopy"}}
	default:
		cands = [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}
		if os.Getenv("WAYLAND_DISPLAY") == "" {
			cands = append(cands[1:], cands[0])
		}
	}
	var last error = errors.New("no clipboard tool found (install xclip, xsel or wl-clipboard)")
	for _, c := range cands {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := exec.CommandContext(ctx, c[0], c[1:]...)
		cmd.Stdin = strings.NewReader(text)
		err := cmd.Run()
		cancel()
		if err == nil {
			return nil
		}
		last = err
	}
	return last
}
