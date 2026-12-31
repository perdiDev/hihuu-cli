package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

// autoPushNative performs a best-effort scoped push to native encrypted endpoints
// after local CLI mutations so changes appear on mobile without manual sync.
func (a *App) autoPushNative(g globalOpts, payload *model.BackupPayload, scope string) {
	if os.Getenv("HIHUU_NO_AUTO_SYNC") == "1" {
		return
	}
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return
	}
	pushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	switch scope {
	case "notes_journals":
		_, err = syncNotesAndJournalsPush(pushCtx, c, payload)
	case "habits":
		_, err = syncHabitsAndLogsPush(pushCtx, c, payload)
	case "focus":
		_, err = syncFocusSessionsPush(pushCtx, c, payload)
	case "journal_templates":
		_, err = syncJournalTemplatesPush(pushCtx, c, payload)
	default:
		return
	}
	if err != nil && !g.jsonOutput {
		fmt.Fprintf(a.Stderr, "Warning: auto-sync failed (%v). Run `hihuu sync push --native` to retry.\n", err)
	}
}

func (a *App) runSync(ctx context.Context, g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "sync",
			Summary: "Synchronize local working copy with Hihuu cloud backup.",
			Usage:   "hihuu sync <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"status", "Compare local store against cloud backup"},
						{"pull", "Download cloud backup to local store"},
						{"push", "Upload local changes to Hihuu cloud"},
					},
				},
			},
			Examples: []string{
				"hihuu sync status",
				"hihuu sync pull",
				"hihuu sync push --native",
			},
			FooterHint: `Run "hihuu sync <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	switch args[0] {
	case "status":
		return a.runSyncStatus(ctx, g)
	case "pull":
		return a.runSyncPull(ctx, g, args[1:])
	case "push":
		return a.runSyncPush(ctx, g, args[1:])
	default:
		return fmt.Errorf("unknown sync subcommand %q", args[0])
	}
}

type syncStatusReport struct {
	State            string `json:"state"`
	StorePath        string `json:"storePath"`
	LocalExists      bool   `json:"localExists"`
	LocalSHA256      string `json:"localSha256,omitempty"`
	LocalDirty       bool   `json:"localDirty"`
	LastSyncedSHA256 string `json:"lastSyncedSha256,omitempty"`
	LastSyncedAt     int64  `json:"lastSyncedAt,omitempty"`
	RemoteExists     bool   `json:"remoteExists"`
	RemoteSHA256     string `json:"remoteSha256,omitempty"`
	RemoteUpdatedAt  int64  `json:"remoteUpdatedAt,omitempty"`
}

func computeSyncState(localExists bool, localSHA, lastSyncedSHA string, remoteExists bool, remoteSHA string) string {
	switch {
	case !localExists && !remoteExists:
		return "uninitialized"
	case localExists && !remoteExists:
		return "local_only"
	case !localExists && remoteExists:
		return "remote_only"
	case strings.EqualFold(localSHA, remoteSHA):
		return "in_sync"
	case lastSyncedSHA != "" && strings.EqualFold(localSHA, lastSyncedSHA):
		return "remote_ahead"
	case lastSyncedSHA != "" && strings.EqualFold(remoteSHA, lastSyncedSHA):
		return "local_ahead"
	default:
		return "diverged"
	}
}

func (a *App) runSyncStatus(ctx context.Context, g globalOpts) error {
	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	dirty, localSHA, st, err := ds.IsDirty()
	if err != nil {
		return err
	}
	localExists := ds.Exists()

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	metaRes, err := c.BackupMeta(ctx)
	if err != nil {
		return err
	}

	var remoteSHA string
	var remoteUpdatedAt int64
	if metaRes.Exists && metaRes.Backup != nil {
		remoteSHA = metaRes.Backup.SHA256
		remoteUpdatedAt = metaRes.Backup.UpdatedAt
	}

	state := computeSyncState(localExists, localSHA, st.LastSyncedSHA256, metaRes.Exists, remoteSHA)
	report := syncStatusReport{
		State:            state,
		StorePath:        ds.StorePath(),
		LocalExists:      localExists,
		LocalSHA256:      localSHA,
		LocalDirty:       dirty,
		LastSyncedSHA256: st.LastSyncedSHA256,
		LastSyncedAt:     st.LastSyncedAt,
		RemoteExists:     metaRes.Exists,
		RemoteSHA256:     remoteSHA,
		RemoteUpdatedAt:  remoteUpdatedAt,
	}

	if g.jsonOutput {
		return a.writeJSON(report)
	}

	badgeLabel := strings.ToUpper(strings.ReplaceAll(report.State, "_", " "))
	badgeColor := uiPrimary
	borderColor := uiPrimary
	var hints []string

	switch state {
	case "in_sync":
		badgeColor = uiSuccess
		borderColor = uiSuccess
	case "local_ahead", "local_only":
		badgeColor = uiWarn
		borderColor = uiWarn
		hints = append(hints, "Run "+formatCommand("hihuu sync push")+" to upload your local changes.")
	case "remote_ahead", "remote_only":
		badgeColor = uiAccent
		borderColor = uiAccent
		hints = append(hints, "Run "+formatCommand("hihuu sync pull")+" to download the latest cloud backup.")
	case "diverged":
		badgeColor = uiDanger
		borderColor = uiDanger
		hints = append(hints,
			"Local and remote have diverged — inspect with "+formatCommand("hihuu backup diff"),
			"Overwrite local with "+formatCommand("hihuu sync pull --force"),
			"Or overwrite remote with "+formatCommand("hihuu sync push --force"),
		)
	case "uninitialized":
		badgeColor = uiMuted
		borderColor = uiSubtle
		hints = append(hints, "Create your first note/habit or run "+formatCommand("hihuu sync pull")+" if you already have a cloud backup.")
	}

	localSHAVal := uiStyleMuted.Render("(none)")
	if report.LocalExists {
		dirtyLabel := uiStyleSuccess.Render("clean")
		if report.LocalDirty {
			dirtyLabel = uiStyleWarn.Render("unsynced changes")
		}
		localSHAVal = fmt.Sprintf("%s (%s)", uiStyleValue.Render(store.ShortID(report.LocalSHA256)), dirtyLabel)
	}
	remoteSHAVal := uiStyleMuted.Render("(none)")
	if report.RemoteExists {
		remoteSHAVal = fmt.Sprintf("%s (updated %s)", uiStyleValue.Render(store.ShortID(report.RemoteSHA256)), uiStyleMuted.Render(formatUnix(report.RemoteUpdatedAt)))
	}

	rows := [][2]string{
		{"State", uiStyleValue.Render(report.State)},
		{"Local Store", uiStyleValue.Render(report.StorePath)},
		{"Local SHA", localSHAVal},
		{"Remote SHA", remoteSHAVal},
	}
	if report.LastSyncedAt > 0 {
		rows = append(rows, [2]string{"Last Synced", uiStyleValue.Render(fmt.Sprintf("%s (%s)", formatUnix(report.LastSyncedAt), store.ShortID(report.LastSyncedSHA256)))})
	}

	sections := []string{renderKV(rows)}
	if len(hints) > 0 {
		hintTitle := "Next steps"
		if state == "diverged" {
			hintTitle = "Action required"
		}
		sections = append(sections, "", renderHintBox(hintTitle, hints, borderColor))
	}
	fmt.Fprintln(a.Stdout, renderCard("Sync Status", renderBadge(badgeLabel, badgeColor), lipgloss.JoinVertical(lipgloss.Left, sections...), borderColor))
	return nil
}

func (a *App) runSyncPull(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("sync pull", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var force bool
	var native bool
	var snapshotID string
	fs.BoolVar(&force, "force", false, "Overwrite uncommitted local changes")
	fs.BoolVar(&native, "native", false, "Pull native encrypted notes, journals, habits, habit logs, and focus sessions instead of backup snapshot")
	fs.StringVar(&snapshotID, "snapshot", "", "Pull a specific snapshot ID instead of latest")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	if native {
		c, _, err := a.apiClient(g, true)
		if err != nil {
			return err
		}
		nres, err := syncNotesAndJournalsPull(ctx, c, ds, a.now().UTC())
		if err != nil {
			return err
		}
		tres, err := syncJournalTemplatesPull(ctx, c, ds, a.now().UTC())
		if err != nil {
			return err
		}
		hres, err := syncHabitsAndLogsPull(ctx, c, ds, a.now().UTC())
		if err != nil {
			return err
		}
		fres, err := syncFocusSessionsPull(ctx, c, ds, a.now().UTC())
		if err != nil {
			return err
		}
		if g.jsonOutput {
			return a.writeJSON(map[string]any{
				"action":                   "pull_native",
				"notesPulled":              nres.NotesPulled,
				"notesDeleted":             nres.NotesDeleted,
				"journalsPulled":           nres.JournalsPulled,
				"journalsDeleted":          nres.JournalsDeleted,
				"journalTemplatesPulled":   tres.TemplatesPulled,
				"journalTemplatesDeleted":  tres.TemplatesDeleted,
				"habitsPulled":             hres.HabitsPulled,
				"habitsDeleted":            hres.HabitsDeleted,
				"logsPulled":               hres.LogsPulled,
				"logsDeleted":              hres.LogsDeleted,
				"focusSessionsPulled":      fres.SessionsPulled,
				"focusSessionsDeleted":     fres.SessionsDeleted,
			})
		}
		fmt.Fprintf(a.Stdout, "Pulled native workspace (%d notes, %d deleted; %d journals, %d deleted; %d templates, %d deleted; %d habits, %d deleted; %d habit logs, %d deleted; %d focus sessions, %d deleted)\n",
			nres.NotesPulled, nres.NotesDeleted, nres.JournalsPulled, nres.JournalsDeleted,
			tres.TemplatesPulled, tres.TemplatesDeleted,
			hres.HabitsPulled, hres.HabitsDeleted, hres.LogsPulled, hres.LogsDeleted,
			fres.SessionsPulled, fres.SessionsDeleted)
		return nil
	}
	dirty, _, _, err := ds.IsDirty()
	if err != nil {
		return err
	}
	if dirty && !force {
		return errors.New("local store has unsynced changes: run `hihuu sync push` first or pass `--force` to overwrite")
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
	computedSHA := model.SHA256Hex(raw)
	if res.SHA256 != "" && !strings.EqualFold(computedSHA, res.SHA256) {
		return fmt.Errorf("backup integrity check failed: expected sha256 %s, got %s", res.SHA256, computedSHA)
	}

	payload, err := model.ParseBackup(raw)
	if err != nil {
		return fmt.Errorf("downloaded backup failed validation: %w", err)
	}

	if err := ds.SaveRaw(raw); err != nil {
		return err
	}
	if err := ds.SaveSyncState(store.SyncState{
		LastSyncedSHA256: computedSHA,
		LastSyncedAt:     a.now().UTC().Unix(),
		RemoteUpdatedAt:  res.UpdatedAt,
	}); err != nil {
		return err
	}

	summary := map[string]any{
		"action":        "pull",
		"storePath":     ds.StorePath(),
		"sha256":        computedSHA,
		"sizeBytes":     len(raw),
		"notesCount":    len(payload.Notes),
		"habitsCount":   len(payload.Habits),
		"journalsCount": len(payload.Journals),
		"focusCount":    len(payload.FocusSessions),
	}
	if g.jsonOutput {
		return a.writeJSON(summary)
	}
	fmt.Fprintf(a.Stdout, "Pulled cloud backup to %s (%d notes, %d habits, %d journals, %d focus sessions, sha256 %s)\n",
		ds.StorePath(), len(payload.Notes), len(payload.Habits), len(payload.Journals), len(payload.FocusSessions), store.ShortID(computedSHA))
	return nil
}

func (a *App) runSyncPush(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("sync push", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var force bool
	var native bool
	fs.BoolVar(&force, "force", false, "Overwrite remote backup even if it changed since last sync")
	fs.BoolVar(&native, "native", false, "Push local notes, journals, habits, habit logs, and focus sessions to encrypted backend endpoints")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	ds, err := a.dataStore()
	if err != nil {
		return err
	}
	if !ds.Exists() {
		return errors.New("local store does not exist yet: pull from cloud (`hihuu sync pull`) or create items first")
	}

	raw, localSHA, err := ds.LoadRaw()
	if err != nil {
		return err
	}
	payload, err := model.ParseBackup(raw)
	if err != nil {
		return fmt.Errorf("local store failed validation: %w", err)
	}
	if native {
		c, _, err := a.apiClient(g, true)
		if err != nil {
			return err
		}
		nres, err := syncNotesAndJournalsPush(ctx, c, payload)
		if err != nil {
			return err
		}
		tres, err := syncJournalTemplatesPush(ctx, c, payload)
		if err != nil {
			return err
		}
		hres, err := syncHabitsAndLogsPush(ctx, c, payload)
		if err != nil {
			return err
		}
		fres, err := syncFocusSessionsPush(ctx, c, payload)
		if err != nil {
			return err
		}
		if g.jsonOutput {
			return a.writeJSON(map[string]any{
				"action":                  "push_native",
				"notesPushed":             nres.NotesPushed,
				"journalsPushed":          nres.JournalsPushed,
				"journalTemplatesPushed":  tres.TemplatesPushed,
				"habitsPushed":            hres.HabitsPushed,
				"logsPushed":              hres.LogsPushed,
				"focusSessionsPushed":     fres.SessionsPushed,
			})
		}
		fmt.Fprintf(a.Stdout, "Pushed native workspace (%d notes, %d journals, %d templates, %d habits, %d habit logs, %d focus sessions)\n",
			nres.NotesPushed, nres.JournalsPushed, tres.TemplatesPushed, hres.HabitsPushed, hres.LogsPushed, fres.SessionsPushed)
		return nil
	}
	st, err := ds.LoadSyncState()
	if err != nil {
		return err
	}

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}

	metaRes, err := c.BackupMeta(ctx)
	if err != nil {
		return err
	}
	if metaRes.Exists && metaRes.Backup != nil {
		remoteSHA := metaRes.Backup.SHA256
		if strings.EqualFold(remoteSHA, localSHA) && !force {
			if err := ds.SaveSyncState(store.SyncState{
				LastSyncedSHA256: localSHA,
				LastSyncedAt:     a.now().UTC().Unix(),
				RemoteUpdatedAt:  metaRes.Backup.UpdatedAt,
			}); err != nil {
				return err
			}
			if g.jsonOutput {
				return a.writeJSON(map[string]any{"action": "noop", "status": "in_sync", "sha256": localSHA})
			}
			fmt.Fprintln(a.Stdout, "Already in sync with cloud backup.")
			return nil
		}
		if !force && (st.LastSyncedSHA256 == "" || !strings.EqualFold(remoteSHA, st.LastSyncedSHA256)) {
			return fmt.Errorf("remote backup changed since last sync (remote %s != last synced %s): run `hihuu sync pull` or pass `--force` to overwrite",
				store.ShortID(remoteSHA), store.ShortID(st.LastSyncedSHA256))
		}
	}

	res, err := c.UploadBackup(ctx, payload)
	if err != nil {
		return err
	}

	// Ensure store.json matches exact uploaded payload bytes so SHA-256 stays aligned.
	uploadedRaw, err := payload.Marshal(false)
	if err == nil && !strings.EqualFold(model.SHA256Hex(uploadedRaw), localSHA) {
		_ = ds.SaveRaw(uploadedRaw)
	}
	syncedSHA := res.Backup.SHA256
	if syncedSHA == "" {
		syncedSHA = model.SHA256Hex(uploadedRaw)
	}

	if err := ds.SaveSyncState(store.SyncState{
		LastSyncedSHA256: syncedSHA,
		LastSyncedAt:     a.now().UTC().Unix(),
		RemoteUpdatedAt:  res.Backup.UpdatedAt,
	}); err != nil {
		return err
	}

	if g.jsonOutput {
		return a.writeJSON(res)
	}
	fmt.Fprintf(a.Stdout, "Pushed local store to cloud (%d notes, %d habits, %d journals, %d bytes, sha256 %s)\n",
		res.Backup.NotesCount, res.Backup.HabitsCount, res.Backup.JournalsCount, res.Backup.SizeBytes, store.ShortID(syncedSHA))
	return nil
}
