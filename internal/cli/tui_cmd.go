package cli

import (
	"errors"
	"flag"
	"fmt"

	"github.com/perdidev/hihuu-cli/internal/tui"
)

func (a *App) runTUI(g globalOpts, args []string) error {
	if g.jsonOutput {
		return errors.New("--json is not supported with the interactive TUI")
	}

	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var tabStr string
	fs.StringVar(&tabStr, "tab", "today", "Initial tab (today|notes|habits|focus|journal)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	initialTab, err := tui.ParseTab(tabStr)
	if err != nil {
		return err
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}

	if err := tui.Run(tui.Options{
		Store:      ds,
		Version:    a.Version,
		UserID:     a.currentUserID(),
		InitialTab: initialTab,
		Now:        a.now,
	}); err != nil {
		return fmt.Errorf("run tui: %w", err)
	}
	return nil
}
