package main

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

func loadSSIDList(path string, count int) ([]string, error) {
	var ssids []string
	if path == "" {
		ssids = bfDefaultSSIDs()
	} else {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		for _, ln := range strings.Split(string(b), "\n") {
			if s := strings.TrimSpace(ln); s != "" {
				ssids = append(ssids, s)
			}
		}
	}
	if len(ssids) == 0 {
		return nil, errors.New("no SSIDs available")
	}
	if count > 0 && count < len(ssids) {
		ssids = ssids[:count]
	}
	return ssids, nil
}

func generatePcap(ssidFile string, count int) ([]byte, []string, error) {
	ssids, err := loadSSIDList(ssidFile, count)
	if err != nil {
		return nil, nil, err
	}
	return bfGenerateCapture(ssids, false), ssids, nil
}

func analyzeCapture(path string) (*Report, error) {
	rep, err := bfAnalyzePath(path)
	if err != nil {
		return nil, err
	}
	r := convert(rep, "Beacon-Flood Analysis", path)
	for _, f := range evilTwinFindings(bfState) {
		r.AddFinding(f)
	}
	return r, nil
}

func evilTwinFindings(res *bfResult) []Finding {
	if res == nil {
		return nil
	}
	ssidToBSSID := map[string]map[string]bool{}
	for bssid, ap := range res.APs {
		for ssid := range ap.SSIDs {
			if ssid == "" {
				continue
			}
			if ssidToBSSID[ssid] == nil {
				ssidToBSSID[ssid] = map[string]bool{}
			}
			ssidToBSSID[ssid][bssid] = true
		}
	}
	var ssids []string
	for s := range ssidToBSSID {
		ssids = append(ssids, s)
	}
	sort.Strings(ssids)
	var out []Finding
	for _, ssid := range ssids {
		bmap := ssidToBSSID[ssid]
		if len(bmap) < 2 {
			continue
		}
		var bssids []string
		for b := range bmap {
			bssids = append(bssids, b)
		}
		sort.Strings(bssids)
		spoofed := 0
		for _, b := range bssids {
			if mb, err := parseMAC(b); err == nil && macIsLocallyAdministered(mb) {
				spoofed++
			}
		}
		sev := SevMedium
		if spoofed > 0 {
			sev = SevHigh
		}
		if len(bssids) >= 3 && spoofed > 0 {
			sev = SevCritical
		}
		out = append(out, Finding{
			ID: "BF-EVILTWIN", Severity: sev, Title: "SSID impersonation / evil-twin candidate",
			Subject: ssid,
			Description: fmt.Sprintf("SSID %q is beaconed by %d distinct BSSIDs (%d locally-administered/spoofed). Multiple APs claiming one SSID is the signature of an evil-twin / KARMA rogue AP luring clients.",
				ssid, len(bssids), spoofed),
			Evidence:    "BSSIDs: " + strings.Join(bssids, ", "),
			ATTCK:       []string{"T1557.002", "T1200"},
			Remediation: "Verify which BSSID is your legitimate AP; investigate the others as rogue; enable WIPS evil-twin detection and 802.11w/MFP.",
		})
	}
	return out
}
