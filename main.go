package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
)

type menuItem struct {
	key, clr, label, desc string
	fn                    func(context.Context)
}

func runModule(fn func(context.Context)) {
	ctx := beginOp()
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				restoreTerminal()
				switch rec.(type) {
				case cancelSignal:
					fmt.Println()
					warnMsg("Operation cancelled.")
				case eofSignal:
					panic(rec)
				default:
					fmt.Println()
					errMsg(fmt.Sprintf("Unexpected error: %v", rec))
					fmt.Println(color(string(debug.Stack()), cDim))
				}
			}
		}()
		fn(ctx)
	}()
	endOp()
	pause()
}

func mainMenu() {
	for {
		clearScreen()
		banner()
		lw := 0
		for _, m := range menuItems {
			lw = max(lw, visLen(m.label))
		}
		for _, m := range menuItems {
			d := ""
			if m.desc != "" {
				d = color("─ "+m.desc, cDim)
			}
			fmt.Printf("  %s  %s %s\n", color("["+m.key+"]", m.clr), color(padRight(m.label, lw), cWhite), d)
		}
		fmt.Println()
		fmt.Println(color(strings.Repeat("─", lineWidth()), cCyan))
		fmt.Print(color("[»] Select option: ", cYellow))
		choice := strings.ToUpper(strings.TrimSpace(readLine(context.Background())))
		if choice == "X" || choice == "Q" || choice == "EXIT" {
			fmt.Println(color("\n  [✔] Goodbye! — "+appWebsite+"\n", cGreen))
			return
		}
		var fn func(context.Context)
		for _, m := range menuItems {
			if m.key == choice {
				fn = m.fn
			}
		}
		if fn == nil {
			if choice != "" {
				errMsg(fmt.Sprintf("Unknown option '%s'. Type ? for help.", choice))
				time.Sleep(time.Second)
			}
			continue
		}
		clearScreen()
		runModule(fn)
	}
}

// parseArgs parses flags placed anywhere on the command line (Go's flag
// package stops at the first positional value) and returns the positionals.
// Everything after a literal "--" is positional.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var tail []string
	for i, a := range args {
		if a == "--" {
			args, tail = args[:i], args[i+1:]
			break
		}
	}
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	return append(pos, tail...), nil
}

func cliFail(msg string) int {
	fmt.Fprintln(os.Stderr, color("[✘] ", cRed+cBold)+msg)
	fmt.Fprintln(os.Stderr, color("    Run '"+appName+" --help' for usage.", cDim))
	return 2
}

// cliFinish prints a report (text or JSON), logs it and optionally saves it.
func cliFinish(r *Report, err error, jsonOut bool, saveFile string) int {
	restoreTerminal()
	if err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, color("\n[!] Cancelled.", cOrange))
			return 130
		}
		fmt.Fprintln(os.Stderr, color("[✘] ", cRed+cBold)+err.Error())
		return 1
	}
	if r == nil {
		return 0
	}
	if jsonOut {
		fmt.Println(r.JSON())
	} else if !r.SkipPrint {
		r.Print()
		fmt.Println()
	}
	logResult(r.Test, r.Target, r.Summary())
	if saveFile != "" {
		content := r.export(formatFromExt(saveFile))
		target := cleanPath(saveFile)
		err := os.MkdirAll(filepath.Dir(target), 0o755)
		if err == nil {
			err = os.WriteFile(target, []byte(content), 0o644)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, color("[✘] ", cRed+cBold)+"save failed: "+err.Error())
			return 1
		}
		if !jsonOut {
			okMsg("Saved → " + color(target, cCyan))
		}
	}
	if r.exitCode != 0 {
		return r.exitCode
	}
	return 0
}

type cliUsageWriter struct{}

func (cliUsageWriter) Title() {
	fmt.Println(color(fmt.Sprintf("%s v%s — %s", appName, appVersion, appTagline), cCyan+cBold))
	fmt.Println(color(appAuthor+"  │  "+appWebsite, cDim))
	fmt.Println()
}

func (cliUsageWriter) H(s string) { fmt.Println(); fmt.Println(color(s, cYellow+cBold)) }

func (cliUsageWriter) F(flag, desc string) {
	fmt.Printf("  %s %s\n", color(padRight(flag, 30), cGreen), color(desc, cWhite))
}

func (cliUsageWriter) E(s string) { fmt.Println("  " + color(s, cDim)) }

func (cliUsageWriter) P(s string) { fmt.Println(s) }

func main() {
	loadConfig()
	if len(os.Args) > 1 {
		os.Exit(cliMain(os.Args[1:]))
	}
	installSignals()
	defer restoreTerminal()
	defer func() {
		if rec := recover(); rec != nil {
			if _, ok := rec.(eofSignal); ok {
				fmt.Println(color("\n\n  [✔] Goodbye! — "+appWebsite+"\n", cGreen))
				return
			}
			restoreTerminal()
			fmt.Println(color(fmt.Sprintf("\n  [✘] Fatal error: %v", rec), cRed))
			fmt.Println(string(debug.Stack()))
			os.Exit(1)
		}
	}()
	mainMenu()
}
