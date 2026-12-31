package tui

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// clipboardCopyFn is overridable in tests to avoid mutating the host OS clipboard.
var clipboardCopyFn = defaultCopyToClipboard

func copyToClipboard(text string) bool {
	if clipboardCopyFn == nil {
		return false
	}
	return clipboardCopyFn(text)
}

func defaultCopyToClipboard(text string) bool {
	if text == "" {
		return false
	}
	if tryNativeClipboard(text) {
		return true
	}
	// Fallback: emit OSC 52 escape sequence to stderr/tty if attached to a terminal.
	return tryOSC52Clipboard(text)
}

func tryNativeClipboard(text string) bool {
	var candidates [][]string
	switch runtime.GOOS {
	case "darwin":
		candidates = [][]string{{"pbcopy"}}
	case "windows":
		candidates = [][]string{{"clip"}}
	default:
		candidates = [][]string{
			{"wl-copy"},
			{"xclip", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--input"},
		}
	}

	for _, argv := range candidates {
		path, err := exec.LookPath(argv[0])
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, path, argv[1:]...)
		cmd.Stdin = strings.NewReader(text)
		err = cmd.Run()
		cancel()
		if err == nil {
			return true
		}
	}
	return false
}

func tryOSC52Clipboard(text string) bool {
	info, err := os.Stderr.Stat()
	if err != nil || (info.Mode()&os.ModeCharDevice) == 0 {
		return false
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	_, err = fmt.Fprintf(os.Stderr, "\x1b]52;c;%s\a", encoded)
	return err == nil
}
