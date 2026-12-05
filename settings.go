package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type setting struct {
	label string
	value func() string
	edit  func()
}

func onOff(b bool) string {
	if b {
		return color("on", cGreen)
	}
	return color("off", cRed)
}

func moduleSettings(ctx context.Context) {
	for {
		printHeader("Settings")
		section("Current values  —  " + configFile)
		items := append(toolSettings(), []setting{
			{"Save directory", func() string { return CFG.SaveDir }, func() {
				d := cleanPath(askDefault("Save directory", CFG.SaveDir))
				if err := os.MkdirAll(d, 0o755); err != nil {
					errMsg("Cannot create directory: " + err.Error())
					return
				}
				abs, _ := filepath.Abs(d)
				CFG.SaveDir = abs
				infoMsg("Resolved: " + abs)
			}},
			{"Clipboard prompt", func() string { return onOff(CFG.Clipboard) }, func() { CFG.Clipboard = !CFG.Clipboard }},
			{"Max history entries", func() string { return strconv.Itoa(CFG.MaxHistory) }, func() {
				CFG.MaxHistory = askInt("Max history entries", CFG.MaxHistory, 10, 100000)
			}},
			{"UTC timestamps", func() string { return onOff(CFG.UTC) }, func() { CFG.UTC = !CFG.UTC }},
		}...)
		keys := "123456789ABCDEFGIJKLMNOPQTUVWYZ"
		for i, it := range items {
			fmt.Printf("  %s  %s %s\n", color("["+string(keys[i])+"]", cGreen), color(padRight(it.label, 24), cWhite), color(trunc(stripANSI(it.value()), 44), cCyan))
		}
		fmt.Printf("  %s  %s\n", color("[R]", cOrange), color("Reset to defaults", cWhite))
		fmt.Printf("  %s  %s\n", color("[0]", cRed), color("Back", cWhite))
		fmt.Println()
		ch := strings.ToUpper(ask("Setting to change"))
		if ch == "0" || ch == "" {
			return
		}
		changed := false
		if ch == "R" {
			if askYN("Reset every setting to its default?", false) {
				CFG = defaultConfig()
				changed = true
			}
		} else if i := strings.Index(keys, ch); i >= 0 && len(ch) == 1 && i < len(items) {
			items[i].edit()
			changed = true
		} else {
			errMsg("Invalid choice.")
		}
		if changed {
			CFG.sanitize()
			if err := saveConfig(); err != nil {
				errMsg("Could not save settings: " + err.Error())
			} else {
				okMsg("Saved.")
			}
		}
		time.Sleep(600 * time.Millisecond)
		clearScreen()
	}
}
