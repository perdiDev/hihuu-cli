package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func (a *App) runBackup(ctx context.Context, g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "backup",
			Summary: "Validate, inspect, pull, push, and manage Hihuu cloud backups.",
			Usage:   "hihuu backup <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"meta", "Show latest cloud backup metadata"},
						{"history", "List available cloud backup snapshots"},
						{"export", "Export local store to a JSON backup file"},
						{"pull", "Download cloud backup to a file"},
						{"push <file>", "Upload a JSON backup file to cloud"},
						{"validate <file>", "Validate a Hihuu backup JSON file"},
						{"inspect <file>", "Print a summary of a backup file's contents"},
						{"diff", "Diff local vs cloud or two backup files"},
						{"restore <src>", "Restore from a snapshot ID or file (requires --yes)"},
						{"delete", "Delete cloud backup (requires --yes)"},
					},
				},
			},
			FooterHint: `Run "hihuu backup <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	switch args[0] {
	case "meta":
		return a.runBackupMeta(ctx, g)
	case "history":
		return a.runBackupHistory(ctx, g)
	case "export":
		return a.runBackupExport(ctx, g, args[1:])
	case "pull":
		return a.runBackupPull(ctx, g, args[1:])
	case "push":
		return a.runBackupPush(ctx, g, args[1:])
	case "validate":
		return a.runBackupValidate(g, args[1:])
	case "inspect":
		return a.runBackupInspect(g, args[1:])
	case "diff":
		return a.runBackupDiff(ctx, g, args[1:])
	case "restore":
		return a.runBackupRestore(ctx, g, args[1:])
	case "delete":
		return a.runBackupDelete(ctx, g, args[1:])
	default:
		return fmt.Errorf("unknown backup subcommand %q", args[0])
	}
}

func (a *App) runBackupMeta(ctx context.Context, g globalOpts) error {
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	res, err := c.BackupMeta(ctx)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}
	if !res.Exists || res.Backup == nil {
		fmt.Fprintln(a.Stdout, "No cloud backup found.")
		return nil
	}
	b := res.Backup
	fmt.Fprintf(a.Stdout, "Version:        %d\n", b.Version)
	fmt.Fprintf(a.Stdout, "Notes:          %d\n", b.NotesCount)
	fmt.Fprintf(a.Stdout, "Focus Sessions: %d\n", b.FocusSessionsCount)
	fmt.Fprintf(a.Stdout, "Habits:         %d\n", b.HabitsCount)
	fmt.Fprintf(a.Stdout, "Journals:       %d\n", b.JournalsCount)
	fmt.Fprintf(a.Stdout, "Size:           %d bytes\n", b.SizeBytes)
	fmt.Fprintf(a.Stdout, "SHA-256:        %s\n", b.SHA256)
	fmt.Fprintf(a.Stdout, "Updated At:     %s\n", formatUnix(b.UpdatedAt))
	return nil
}

func (a *App) runBackupHistory(ctx context.Context, g globalOpts) error {
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	snaps, err := c.BackupHistory(ctx)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(snaps)
	}
	if len(snaps) == 0 {
		fmt.Fprintln(a.Stdout, "No backup snapshots found.")
		return nil
	}
	rows := make([][]string, 0, len(snaps))
	for _, s := range snaps {
		rows = append(rows, []string{
			uiStyleMuted.Render(s.ID),
			fmt.Sprintf("v%d", s.Version),
			fmt.Sprintf("%d", s.NotesCount),
			fmt.Sprintf("%d", s.HabitsCount),
			fmt.Sprintf("%d", s.JournalsCount),
			fmt.Sprintf("%d B", s.SizeBytes),
			formatUnix(s.UpdatedAt),
		})
	}
	fmt.Fprintln(a.Stdout, renderStyledTable([]string{"SNAPSHOT ID", "VER", "NOTES", "HABITS", "JOURNALS", "SIZE", "UPDATED AT"}, rows))
	return nil
}

func (a *App) runBackupPull(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("backup pull", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var outPath, snapshotID string
	fs.StringVar(&outPath, "output", "", "Write backup JSON to file path (default: stdout)")
	fs.StringVar(&snapshotID, "snapshot", "", "Download a specific snapshot ID instead of latest")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}

	var res *model.BackupResponse
	if strings.TrimSpace(snapshotID) != "" {
		res, err = c.DownloadBackupSnapshot(ctx, snapshotID)
	} else {
		res, err = c.DownloadBackup(ctx)
	}
	if err != nil {
		return err
	}

	raw := []byte(res.Payload)
	if res.SHA256 != "" {
		gotHash := model.SHA256Hex(raw)
		if !strings.EqualFold(gotHash, res.SHA256) {
			return fmt.Errorf("backup integrity check failed: expected sha256 %s, got %s", res.SHA256, gotHash)
		}
	}

	if _, err := model.ParseBackup(raw); err != nil {
		return fmt.Errorf("downloaded backup failed validation: %w", err)
	}

	if strings.TrimSpace(outPath) == "" {
		_, err = a.Stdout.Write(raw)
		if err == nil && len(raw) > 0 && raw[len(raw)-1] != '\n' {
			_, err = a.Stdout.Write([]byte("\n"))
		}
		return err
	}

	if err := os.WriteFile(outPath, raw, 0o600); err != nil {
		return fmt.Errorf("write backup file %s: %w", outPath, err)
	}
	if g.jsonOutput {
		return a.writeJSON(map[string]any{
			"output": outPath,
			"sha256": res.SHA256,
			"size":   len(raw),
		})
	}
	fmt.Fprintf(a.Stdout, "Saved verified backup to %s (%d bytes)\n", outPath, len(raw))
	return nil
}

func (a *App) runBackupExport(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("backup export", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var outPath string
	fs.StringVar(&outPath, "output", "", "Write workspace backup JSON to file path (default: stdout)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}

	raw, err := c.ExportWorkspaceBackup(ctx)
	if err != nil {
		return err
	}

	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err != nil {
		return fmt.Errorf("format workspace backup JSON: %w", err)
	}
	pretty.WriteByte('\n')

	if strings.TrimSpace(outPath) == "" {
		_, err = a.Stdout.Write(pretty.Bytes())
		return err
	}

	if err := os.WriteFile(outPath, pretty.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write workspace backup file %s: %w", outPath, err)
	}
	if g.jsonOutput {
		return a.writeJSON(map[string]any{
			"output": outPath,
			"size":   pretty.Len(),
		})
	}
	fmt.Fprintf(a.Stdout, "Saved workspace backup to %s (%d bytes)\n", outPath, pretty.Len())
	return nil
}

func (a *App) runBackupPush(ctx context.Context, g globalOpts, args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("usage: hihuu backup push <file.json>")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("read backup file: %w", err)
	}
	payload, err := model.ParseBackup(raw)
	if err != nil {
		return fmt.Errorf("invalid backup file: %w", err)
	}

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	res, err := c.UploadBackup(ctx, payload)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}
	fmt.Fprintf(a.Stdout, "Uploaded backup (v%d, %d notes, %d habits, %d journals, %d bytes, sha256 %s)\n",
		res.Backup.Version, res.Backup.NotesCount, res.Backup.HabitsCount, res.Backup.JournalsCount,
		res.Backup.SizeBytes, res.Backup.SHA256)
	return nil
}

func (a *App) runBackupValidate(g globalOpts, args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("usage: hihuu backup validate <file.json>")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("read backup file: %w", err)
	}
	payload, err := model.ParseBackup(raw)
	if err != nil {
		return err
	}
	summary := map[string]any{
		"valid":              true,
		"version":            payload.Version,
		"sizeBytes":          len(raw),
		"sha256":             model.SHA256Hex(raw),
		"notesCount":         len(payload.Notes),
		"focusSessionsCount": len(payload.FocusSessions),
		"habitsCount":        len(payload.Habits),
		"habitLogsCount":     len(payload.HabitLogs),
		"journalTemplates":   len(payload.JournalTemplates),
		"journalsCount":      len(payload.Journals),
	}
	if g.jsonOutput {
		return a.writeJSON(summary)
	}
	fmt.Fprintf(a.Stdout, "Valid Hihuu backup v%d (%d bytes, sha256 %s)\n",
		payload.Version, len(raw), model.SHA256Hex(raw))
	return nil
}

func (a *App) runBackupInspect(g globalOpts, args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("usage: hihuu backup inspect <file.json>")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("read backup file: %w", err)
	}
	payload, err := model.ParseBackup(raw)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(payload)
	}

	fmt.Fprintf(a.Stdout, "Hihuu Backup v%d (%d bytes)\n", payload.Version, len(raw))
	if !payload.ExportedAt.IsZero() {
		fmt.Fprintf(a.Stdout, "Exported At: %s\n", payload.ExportedAt.UTC().Format("2006-01-02T15:04:05Z"))
	}
	fmt.Fprintf(a.Stdout, "\nCounts:\n")
	fmt.Fprintf(a.Stdout, "  Notes:             %d\n", len(payload.Notes))
	fmt.Fprintf(a.Stdout, "  Focus Sessions:    %d\n", len(payload.FocusSessions))
	fmt.Fprintf(a.Stdout, "  Habits:            %d (logs: %d)\n", len(payload.Habits), len(payload.HabitLogs))
	fmt.Fprintf(a.Stdout, "  Journals:          %d (templates: %d)\n", len(payload.Journals), len(payload.JournalTemplates))

	if len(payload.Notes) > 0 {
		fmt.Fprintln(a.Stdout, "\nNotes:")
		limit := min(10, len(payload.Notes))
		for i := 0; i < limit; i++ {
			n := payload.Notes[i]
			pin := ""
			if n.IsPinned {
				pin = " [pinned]"
			}
			fmt.Fprintf(a.Stdout, "  - %s%s\n", n.DisplayTitle(), pin)
		}
		if len(payload.Notes) > limit {
			fmt.Fprintf(a.Stdout, "  ... and %d more\n", len(payload.Notes)-limit)
		}
	}
	return nil
}

func (a *App) runBackupDelete(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("backup delete", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var yes bool
	fs.BoolVar(&yes, "yes", false, "Confirm deletion of cloud backup")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if !yes {
		return errors.New("refusing to delete cloud backup without --yes")
	}

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	res, err := c.DeleteBackup(ctx)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}
	if res.Deleted {
		fmt.Fprintln(a.Stdout, "Deleted cloud backup.")
	} else {
		fmt.Fprintln(a.Stdout, "No cloud backup existed to delete.")
	}
	return nil
}

func (a *App) runBackupRestore(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("backup restore", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var yes, syncLocal bool
	fs.BoolVar(&yes, "yes", false, "Confirm restoring backup data")
	fs.BoolVar(&syncLocal, "sync-local", false, "Also overwrite local working copy and update sync state (snapshot restore only)")

	var target string
	parseArgs := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		target = strings.TrimSpace(args[0])
		parseArgs = args[1:]
	}
	if err := fs.Parse(parseArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if target == "" && fs.NArg() > 0 {
		target = strings.TrimSpace(fs.Arg(0))
	}
	if target == "" {
		return errors.New("usage: hihuu backup restore <snapshot-id|file.json> --yes [--sync-local]")
	}
	if isWorkspaceBackupFileTarget(target) {
		return a.runBackupRestoreWorkspaceFile(ctx, g, target, yes)
	}
	snapshotID := target
	if !yes {
		return fmt.Errorf("refusing to overwrite active cloud backup with snapshot %s without --yes", snapshotID)
	}

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}

	snapRes, err := c.DownloadBackupSnapshot(ctx, snapshotID)
	if err != nil {
		return err
	}

	raw := []byte(snapRes.Payload)
	if snapRes.SHA256 != "" {
		gotHash := model.SHA256Hex(raw)
		if !strings.EqualFold(gotHash, snapRes.SHA256) {
			return fmt.Errorf("snapshot integrity check failed: expected sha256 %s, got %s", snapRes.SHA256, gotHash)
		}
	}

	payload, err := model.ParseBackup(raw)
	if err != nil {
		return fmt.Errorf("snapshot %s failed validation: %w", snapshotID, err)
	}

	uploadRes, err := c.UploadBackup(ctx, payload)
	if err != nil {
		return err
	}

	if syncLocal {
		ds, err := a.dataStore()
		if err != nil {
			return err
		}
		if err := ds.SaveRaw(raw); err != nil {
			return fmt.Errorf("update local store after restore: %w", err)
		}
		state := store.SyncState{
			LastSyncedSHA256: model.SHA256Hex(raw),
			LastSyncedAt:     a.now().UTC().Unix(),
			RemoteUpdatedAt:  uploadRes.Backup.UpdatedAt,
		}
		if err := ds.SaveSyncState(state); err != nil {
			return fmt.Errorf("update sync state after restore: %w", err)
		}
	}

	if g.jsonOutput {
		return a.writeJSON(map[string]any{
			"restoredSnapshotId": snapshotID,
			"syncedLocal":        syncLocal,
			"backup":             uploadRes.Backup,
		})
	}
	fmt.Fprintf(a.Stdout, "Restored snapshot %s as active cloud backup (v%d, %d notes, %d habits, %d journals, sha256 %s)\n",
		snapshotID, uploadRes.Backup.Version, uploadRes.Backup.NotesCount, uploadRes.Backup.HabitsCount,
		uploadRes.Backup.JournalsCount, uploadRes.Backup.SHA256)
	if syncLocal {
		fmt.Fprintln(a.Stdout, "Local working copy updated and marked synced.")
	}
	return nil
}

func isWorkspaceBackupFileTarget(target string) bool {
	if strings.HasSuffix(strings.ToLower(target), ".json") {
		return true
	}
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		return true
	}
	return false
}

func (a *App) runBackupRestoreWorkspaceFile(ctx context.Context, g globalOpts, filePath string, yes bool) error {
	if !yes {
		return fmt.Errorf("refusing to restore native workspace from %s without --yes", filePath)
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read workspace backup file %s: %w", filePath, err)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return fmt.Errorf("invalid workspace backup JSON in %s", filePath)
	}

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	res, err := c.RestoreWorkspaceBackup(ctx, json.RawMessage(raw))
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}
	fmt.Fprintf(
		a.Stdout,
		"Restored native workspace from %s (%d task lists, %d tasks, %d calendars, %d calendar events, %d notes, %d journals, %d journal templates, %d habits, %d habit logs, %d focus sessions)\n",
		filePath,
		res.Restored.TaskLists,
		res.Restored.Tasks,
		res.Restored.Calendars,
		res.Restored.CalendarEvents,
		res.Restored.Notes,
		res.Restored.JournalEntries,
		res.Restored.JournalTemplates,
		res.Restored.Habits,
		res.Restored.HabitLogs,
		res.Restored.FocusSessions,
	)
	return nil
}

func (a *App) runBackupDiff(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("backup diff", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var snapshotID string
	fs.StringVar(&snapshotID, "snapshot", "", "Compare local store against a specific cloud snapshot ID")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	pos := fs.Args()
	var (
		basePayload, targetPayload *model.BackupPayload
		baseLabel, targetLabel     string
	)

	switch len(pos) {
	case 0:
		// Compare cloud backup (base) -> local store (target)
		c, _, err := a.apiClient(g, true)
		if err != nil {
			return err
		}
		var res *model.BackupResponse
		if strings.TrimSpace(snapshotID) != "" {
			res, err = c.DownloadBackupSnapshot(ctx, snapshotID)
			baseLabel = "cloud:" + snapshotID
		} else {
			res, err = c.DownloadBackup(ctx)
			baseLabel = "cloud:latest"
		}
		if err != nil {
			return err
		}
		basePayload, err = model.ParseBackup([]byte(res.Payload))
		if err != nil {
			return fmt.Errorf("parse cloud backup: %w", err)
		}

		ds, err := a.dataStore()
		if err != nil {
			return err
		}
		targetPayload, err = ds.Load()
		if err != nil {
			return err
		}
		targetLabel = "local:" + ds.StorePath()

	case 2:
		baseRaw, err := os.ReadFile(pos[0])
		if err != nil {
			return fmt.Errorf("read base backup %s: %w", pos[0], err)
		}
		basePayload, err = model.ParseBackup(baseRaw)
		if err != nil {
			return fmt.Errorf("parse base backup %s: %w", pos[0], err)
		}
		targetRaw, err := os.ReadFile(pos[1])
		if err != nil {
			return fmt.Errorf("read target backup %s: %w", pos[1], err)
		}
		targetPayload, err = model.ParseBackup(targetRaw)
		if err != nil {
			return fmt.Errorf("parse target backup %s: %w", pos[1], err)
		}
		baseLabel = pos[0]
		targetLabel = pos[1]

	default:
		return errors.New("usage: hihuu backup diff [<base.json> <target.json>] [--snapshot <id>]")
	}

	diff := store.DiffBackups(basePayload, targetPayload)
	if g.jsonOutput {
		return a.writeJSON(map[string]any{
			"base":         baseLabel,
			"target":       targetLabel,
			"totalChanges": diff.TotalChanges(),
			"diff":         diff,
		})
	}

	fmt.Fprintf(a.Stdout, "Diff: %s -> %s\n", baseLabel, targetLabel)
	if diff.TotalChanges() == 0 {
		fmt.Fprintln(a.Stdout, "No differences found.")
		return nil
	}

	sections := []struct {
		name string
		d    store.EntityDiff
	}{
		{"Notes", diff.Notes},
		{"Focus Sessions", diff.FocusSessions},
		{"Habits", diff.Habits},
		{"Habit Logs", diff.HabitLogs},
		{"Journal Templates", diff.JournalTemplates},
		{"Journals", diff.Journals},
	}

	rows := make([][]string, 0, len(sections))
	for _, s := range sections {
		if s.d.Total() == 0 {
			continue
		}
		rows = append(rows, []string{
			s.name,
			uiStyleSuccess.Render(fmt.Sprintf("+%d", len(s.d.Added))),
			uiStyleWarn.Render(fmt.Sprintf("~%d", len(s.d.Modified))),
			uiStyleDanger.Render(fmt.Sprintf("-%d", len(s.d.Removed))),
		})
	}
	fmt.Fprintln(a.Stdout, renderStyledTable([]string{"COLLECTION", "ADDED", "MODIFIED", "REMOVED"}, rows))
	fmt.Fprintf(a.Stdout, "\nTotal changes: %d\n", diff.TotalChanges())
	return nil
}
