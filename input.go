package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

type cancelSignal struct{}

type eofSignal struct{}

var (
	inLines  = make(chan string)
	inEOF    = make(chan struct{})
	inOnce   sync.Once
	opMu     sync.Mutex
	opCtx    = context.Background()
	opCancel context.CancelFunc
)

func startStdinPump() {
	inOnce.Do(func() {
		go func() {
			r := bufio.NewReaderSize(os.Stdin, 1<<20)
			for {
				s, err := r.ReadString('\n')
				if s != "" {
					inLines <- strings.TrimRight(s, "\r\n")
				}
				if err != nil {
					close(inEOF)
					return
				}
			}
		}()
	})
}

func readLine(ctx context.Context) string {
	startStdinPump()
	select {
	case s := <-inLines:
		return s
	case <-inEOF:
		panic(eofSignal{})
	case <-ctx.Done():
		panic(cancelSignal{})
	}
}

func currentCtx() context.Context {
	opMu.Lock()
	defer opMu.Unlock()
	return opCtx
}

func beginOp() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	opMu.Lock()
	opCtx, opCancel = ctx, cancel
	opMu.Unlock()
	return ctx
}

func endOp() {
	opMu.Lock()
	if opCancel != nil {
		opCancel()
	}
	opCtx, opCancel = context.Background(), nil
	opMu.Unlock()
}

// freshCtx starts a new operation context after a live view was stopped
// with Ctrl+C, so the summary prompts still work.
func freshCtx() context.Context {
	endOp()
	return beginOp()
}

func installSignals() {
	ch := make(chan os.Signal, 2)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		for sig := range ch {
			opMu.Lock()
			ctx, cancel := opCtx, opCancel
			opMu.Unlock()
			if sig == os.Interrupt && cancel != nil && ctx.Err() == nil {
				cancel()
				continue
			}
			restoreTerminal()
			fmt.Println(color("\n\n  [!] Interrupted. Goodbye!\n", cYellow))
			os.Exit(0)
		}
	}()
}

func ask(label string) string {
	fmt.Print(color("  [»] "+label+": ", cCyan))
	return strings.TrimSpace(readLine(currentCtx()))
}

// askRaw keeps leading/trailing spaces (for literal text input).
func askRaw(label string) string {
	fmt.Print(color("  [»] "+label+": ", cCyan))
	return readLine(currentCtx())
}

func askDefault(label, def string) string {
	s := ask(fmt.Sprintf("%s [%s]", label, def))
	if s == "" {
		return def
	}
	return s
}

func askRequired(label string) string {
	for {
		if s := ask(label); s != "" {
			return s
		}
		errMsg("A value is required.")
	}
}

func askInt(label string, def, lo, hi int) int {
	for {
		s := askDefault(label, strconv.Itoa(def))
		v, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
		if err == nil && v >= lo && v <= hi {
			return v
		}
		errMsg(fmt.Sprintf("Enter a whole number between %d and %d.", lo, hi))
	}
}

func askFloat(label string, def, lo, hi float64) float64 {
	for {
		s := askDefault(label, strconv.FormatFloat(def, 'f', -1, 64))
		v, err := strconv.ParseFloat(s, 64)
		if err == nil && v >= lo && v <= hi {
			return v
		}
		errMsg(fmt.Sprintf("Enter a number between %g and %g.", lo, hi))
	}
}

func askYN(label string, def bool) bool {
	h := "[y/N]"
	if def {
		h = "[Y/n]"
	}
	fmt.Print(color(fmt.Sprintf("  [»] %s %s: ", label, h), cYellow))
	s := strings.ToLower(strings.TrimSpace(readLine(currentCtx())))
	if s == "" {
		return def
	}
	return s == "y" || s == "yes"
}

func cleanPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, `'"`)
	if strings.HasPrefix(p, "file://") {
		if u, err := url.PathUnescape(strings.TrimPrefix(p, "file://")); err == nil {
			p = u
		}
	}
	return expandHome(p)
}

// askFile asks for an existing regular file (drag-and-drop quotes are removed).
func askFile(label string) string {
	for {
		p := cleanPath(askRequired(label))
		st, err := os.Stat(p)
		switch {
		case err != nil:
			errMsg("Not found: " + p)
		case st.IsDir():
			errMsg("That is a directory, a file is needed: " + p)
		default:
			return p
		}
	}
}

func askDir(label, def string) string {
	for {
		var p string
		if def != "" {
			p = cleanPath(askDefault(label, def))
		} else {
			p = cleanPath(askRequired(label))
		}
		st, err := os.Stat(p)
		if err == nil && st.IsDir() {
			return p
		}
		errMsg("Not a directory: " + p)
	}
}

// askMultiline reads lines until a blank line (paste friendly).
func askMultiline(prompt string) string {
	fmt.Println(color("  [*] "+prompt+" — blank line to finish.", cDim))
	var lines []string
	for {
		fmt.Print(color("  │  ", cDim))
		l := readLine(currentCtx())
		if l == "" {
			if len(lines) > 0 {
				break
			}
			fmt.Println(color("  [!] Input required.", cOrange))
			continue
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n")
}

func menuChoice(options [][2]string, prompt string) string {
	for _, o := range options {
		fmt.Printf("  %s  %s\n", color("["+o[0]+"]", cGreen), color(o[1], cWhite))
	}
	fmt.Println()
	for {
		ch := strings.ToUpper(ask(prompt))
		for _, o := range options {
			if ch == strings.ToUpper(o[0]) {
				return o[0]
			}
		}
		errMsg("Invalid choice.")
	}
}

func pause() {
	fmt.Print(color("\n[↩] Press Enter to return...", cYellow))
	readLine(context.Background())
}

// handleErr reports an engine error. Cancellation unwinds the module.
func handleErr(err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, context.Canceled) {
		panic(cancelSignal{})
	}
	fmt.Println()
	errMsg(err.Error())
	return false
}

func expandHome(p string) string {
	if p == "~" {
		return homeDir
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(homeDir, p[2:])
	}
	return p
}
