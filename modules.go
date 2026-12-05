package main

import (
	"context"
	"fmt"
)

func moduleAnalyze(ctx context.Context) {
	printHeader("Analyze Capture for Beacon Flooding")
	hintMsg("Feed an 802.11 capture (.pcap/.pcapng) you already collected.")
	p := askFile("Capture file (pcap / pcapng)")
	r, err := analyzeCapture(cleanPath(p))
	if !handleErr(err) {
		return
	}
	finishReport(r)
}

func moduleGenerate(ctx context.Context) {
	printHeader("Beacon / SSID Flood Generator (offline lab)")
	warnMsg("Crafted frames are written to a pcap for authorized lab replay ONLY — no transmit.")
	ssidFile := ""
	if askYN("Use a custom SSID list file?", false) {
		ssidFile = cleanPath(askFile("SSID list (one per line)"))
	}
	count := askInt("Number of SSIDs (0 = all)", 0, 0, 100000)
	data, ssids, err := generatePcap(ssidFile, count)
	if !handleErr(err) {
		return
	}
	okMsg(fmt.Sprintf("Crafted %d-SSID beacon set (%d bytes pcap).", len(ssids), len(data)))
	sample := craftBeaconSec([]byte{0x02, 0x11, 0x22, 0x00, 0x00, 0x01}, ssids[0], 1, "OPEN")
	section("Sample beacon frame")
	fmt.Printf("  SSID        : %s\n", ssids[0])
	fmt.Printf("  Frame length: %d bytes\n", len(sample))
	fmt.Println(hexDumpBlock(sample, len(sample)))
	p := saveToLocation(data, "obeaconflood_lab.pcap")
	if p != "" {
		logResult("Generate Lab Pcap", p, fmt.Sprintf("%d-SSID synthetic beacon capture", len(ssids)))
	}
}

func moduleDemo(ctx context.Context) {
	printHeader("Synthetic Demo")
	rep := bfDemoReport()
	finishReport(convert(rep, "Beacon-Flood Analysis", "synthetic-demo"))
}

var menuItems []menuItem

func init() {
	menuItems = []menuItem{
		{"1", cGreen, "Analyze Capture", "Detect beacon/SSID flooding in a pcap", moduleAnalyze},
		{"2", cMagenta, "Generate Lab Pcap", "Craft a synthetic beacon-set (offline)", moduleGenerate},
		{"3", cCyan, "Demo", "Run the analyzer on a synthetic capture", moduleDemo},
		{"S", cYellow, "Settings", "Rows", moduleSettings},
		{"H", cYellow, "History", "View & search past runs", showHistory},
		{"?", cBlue, "Help", "Usage guide", showHelp},
		{"X", cRed, "Exit", "", nil},
	}
}

func toolHelp(h helpBox) {
	h.Hdr("WHAT IT DOES")
	h.Rows("Offline 802.11 beacon-flood lab. It parses a pcap/pcapng you already",
		"captured — through a full radiotap + 802.11 management-frame parser — and",
		"flags rogue-AP / SSID-flood behaviour: one BSSID fanning out many SSIDs,",
		"abnormal BSSID counts, excessive beacon rates and randomized MACs. It can",
		"also craft a synthetic beacon-set pcap for authorized lab replay.")
	h.End()
	h.Hdr("IMPORTANT")
	h.Rows("OBeaconFlood never transmits. It reads capture files and writes pcap",
		"files to disk; replaying them on the air is out of scope and your",
		"responsibility on networks you are authorized to test.")
	h.End()
	h.Hdr("CLI USAGE  (scripting)")
	h.Rows("OBeaconFlood --help",
		"OBeaconFlood --analyze capture.pcapng --json   (exit 3 on HIGH/CRITICAL)",
		"OBeaconFlood --generate --ssids list.txt --count 50 --out lab.pcap",
		"OBeaconFlood --demo")
	h.End()
}
