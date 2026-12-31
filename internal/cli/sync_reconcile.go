package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/model"
	"github.com/perdidev/hihuu-cli/internal/store"
)

func localPayloadHasData(p *model.BackupPayload) bool {
	if p == nil {
		return false
	}
	return len(p.Notes) > 0 ||
		len(p.Habits) > 0 ||
		len(p.HabitLogs) > 0 ||
		len(p.Journals) > 0 ||
		len(p.FocusSessions) > 0
}

func formatPayloadSummary(p *model.BackupPayload) string {
	if p == nil {
		return "empty"
	}
	return fmt.Sprintf("%d notes, %d habits, %d journals, %d focus sessions",
		len(p.Notes), len(p.Habits), len(p.Journals), len(p.FocusSessions))
}

// mergeBackupPayloads combines local and remote backup payloads without losing unique
// offline or cloud items. For items sharing the same ID, the one with the newer
// UpdatedAt (or CompletedAt) timestamp wins.
func mergeBackupPayloads(local, remote *model.BackupPayload, now time.Time) *model.BackupPayload {
	if local == nil && remote == nil {
		return store.EmptyPayload(now)
	}
	if local == nil {
		cp := *remote
		return &cp
	}
	if remote == nil {
		cp := *local
		return &cp
	}

	version := remote.Version
	if local.Version > version {
		version = local.Version
	}
	if version < 1 {
		version = model.BackupFormatVersion
	}

	// Merge Notes by ID (newest UpdatedAt wins)
	noteMap := make(map[string]model.Note, len(remote.Notes)+len(local.Notes))
	noteOrder := make([]string, 0, len(remote.Notes)+len(local.Notes))
	for _, n := range remote.Notes {
		if _, ok := noteMap[n.ID]; !ok {
			noteOrder = append(noteOrder, n.ID)
		}
		noteMap[n.ID] = n
	}
	for _, n := range local.Notes {
		if existing, ok := noteMap[n.ID]; !ok {
			noteOrder = append(noteOrder, n.ID)
			noteMap[n.ID] = n
		} else if !n.UpdatedAt.Before(existing.UpdatedAt.Time) {
			noteMap[n.ID] = n
		}
	}
	notes := make([]model.Note, 0, len(noteOrder))
	for _, id := range noteOrder {
		notes = append(notes, noteMap[id])
	}

	// Merge Habits by ID
	habitMap := make(map[string]model.Habit, len(remote.Habits)+len(local.Habits))
	habitOrder := make([]string, 0, len(remote.Habits)+len(local.Habits))
	for _, h := range remote.Habits {
		if _, ok := habitMap[h.ID]; !ok {
			habitOrder = append(habitOrder, h.ID)
		}
		habitMap[h.ID] = h
	}
	for _, h := range local.Habits {
		if existing, ok := habitMap[h.ID]; !ok {
			habitOrder = append(habitOrder, h.ID)
			habitMap[h.ID] = h
		} else if !h.UpdatedAt.Before(existing.UpdatedAt.Time) {
			habitMap[h.ID] = h
		}
	}
	habits := make([]model.Habit, 0, len(habitOrder))
	for _, id := range habitOrder {
		habits = append(habits, habitMap[id])
	}

	// Merge HabitLogs by (HabitID, DateKey) — higher CompletedCount or completed status wins
	logKey := func(l model.HabitLog) string { return l.HabitID + "::" + l.DateKey }
	logMap := make(map[string]model.HabitLog, len(remote.HabitLogs)+len(local.HabitLogs))
	logOrder := make([]string, 0, len(remote.HabitLogs)+len(local.HabitLogs))
	for _, l := range remote.HabitLogs {
		k := logKey(l)
		if _, ok := logMap[k]; !ok {
			logOrder = append(logOrder, k)
		}
		logMap[k] = l
	}
	for _, l := range local.HabitLogs {
		k := logKey(l)
		if existing, ok := logMap[k]; !ok {
			logOrder = append(logOrder, k)
			logMap[k] = l
		} else if l.CompletedCount > existing.CompletedCount || (bool(l.IsCompleted) && !bool(existing.IsCompleted)) {
			logMap[k] = l
		}
	}
	habitLogs := make([]model.HabitLog, 0, len(logOrder))
	for _, k := range logOrder {
		habitLogs = append(habitLogs, logMap[k])
	}

	// Merge JournalTemplates by ID
	tmplMap := make(map[string]model.JournalTemplate, len(remote.JournalTemplates)+len(local.JournalTemplates))
	tmplOrder := make([]string, 0, len(remote.JournalTemplates)+len(local.JournalTemplates))
	for _, t := range remote.JournalTemplates {
		if _, ok := tmplMap[t.ID]; !ok {
			tmplOrder = append(tmplOrder, t.ID)
		}
		tmplMap[t.ID] = t
	}
	for _, t := range local.JournalTemplates {
		if existing, ok := tmplMap[t.ID]; !ok {
			tmplOrder = append(tmplOrder, t.ID)
			tmplMap[t.ID] = t
		} else if !t.UpdatedAt.Before(existing.UpdatedAt.Time) {
			tmplMap[t.ID] = t
		}
	}
	templates := make([]model.JournalTemplate, 0, len(tmplOrder))
	for _, id := range tmplOrder {
		templates = append(templates, tmplMap[id])
	}

	// Merge Journals by ID
	jMap := make(map[string]model.JournalEntry, len(remote.Journals)+len(local.Journals))
	jOrder := make([]string, 0, len(remote.Journals)+len(local.Journals))
	for _, j := range remote.Journals {
		if _, ok := jMap[j.ID]; !ok {
			jOrder = append(jOrder, j.ID)
		}
		jMap[j.ID] = j
	}
	for _, j := range local.Journals {
		if existing, ok := jMap[j.ID]; !ok {
			jOrder = append(jOrder, j.ID)
			jMap[j.ID] = j
		} else if !j.UpdatedAt.Before(existing.UpdatedAt.Time) {
			jMap[j.ID] = j
		}
	}
	journals := make([]model.JournalEntry, 0, len(jOrder))
	for _, id := range jOrder {
		journals = append(journals, jMap[id])
	}

	// Merge FocusSessions by ID
	fsMap := make(map[string]model.FocusSession, len(remote.FocusSessions)+len(local.FocusSessions))
	fsOrder := make([]string, 0, len(remote.FocusSessions)+len(local.FocusSessions))
	for _, s := range remote.FocusSessions {
		if _, ok := fsMap[s.ID]; !ok {
			fsOrder = append(fsOrder, s.ID)
		}
		fsMap[s.ID] = s
	}
	for _, s := range local.FocusSessions {
		if _, ok := fsMap[s.ID]; !ok {
			fsOrder = append(fsOrder, s.ID)
			fsMap[s.ID] = s
		}
	}
	focusSessions := make([]model.FocusSession, 0, len(fsOrder))
	for _, id := range fsOrder {
		focusSessions = append(focusSessions, fsMap[id])
	}

	return &model.BackupPayload{
		App:              model.BackupAppID,
		Version:          version,
		ExportedAt:       model.FlexTime{Time: now.UTC()},
		Notes:            notes,
		FocusSessions:    focusSessions,
		Habits:           habits,
		HabitLogs:        habitLogs,
		JournalTemplates: templates,
		Journals:         journals,
	}
}

// reconcilePostLoginSync safeguards offline local data when a user logs in later.
// If both local offline data and a cloud backup exist, it asks the user whether
// to merge both, push local data, overwrite local with cloud, or skip for now.
func (a *App) reconcilePostLoginSync(ctx context.Context, g globalOpts, ds *store.LocalStore) error {
	if ds == nil {
		var err error
		ds, err = a.dataStore()
		if err != nil {
			return err
		}
	}
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	metaRes, err := c.BackupMeta(ctx)
	if err != nil {
		return err
	}

	localExists := ds.Exists()
	var localPayload *model.BackupPayload
	if localExists {
		localPayload, err = ds.Load()
		if err != nil {
			return err
		}
	}
	dirty, localSHA, _, err := ds.IsDirty()
	if err != nil {
		return err
	}

	hasLocalData := localExists && localPayloadHasData(localPayload)

	// Already in sync with remote
	if metaRes.Exists && metaRes.Backup != nil && localExists && !dirty && localSHA == metaRes.Backup.SHA256 {
		return nil
	}

	// No local data yet: safe to pull directly from cloud
	if !hasLocalData {
		if metaRes.Exists {
			return a.runSyncPull(ctx, g, []string{"--force"})
		}
		return nil
	}

	// Local has offline data, remote has no backup yet
	if !metaRes.Exists || metaRes.Backup == nil {
		if !a.isInteractive(g) {
			return nil
		}
		ok, err := a.promptConfirm(
			fmt.Sprintf("You have offline data (%s) and no cloud backup yet. Upload it now?", formatPayloadSummary(localPayload)),
			true,
		)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		if ok {
			return a.runSyncPush(ctx, g, nil)
		}
		return nil
	}

	// Both local offline data and remote cloud backup exist and differ
	if !a.isInteractive(g) {
		return nil
	}

	remoteSummary := fmt.Sprintf("%d notes, %d habits, %d journals",
		metaRes.Backup.NotesCount, metaRes.Backup.HabitsCount, metaRes.Backup.JournalsCount)
	rows := [][2]string{
		{"Local (Offline)", uiStyleWarn.Render(formatPayloadSummary(localPayload))},
		{"Cloud Backup", uiStyleCmd.Render(remoteSummary)},
	}
	fmt.Fprintln(a.Stderr, renderCard(
		"Offline Data Detected",
		renderBadge("SYNC CHOICE", uiWarn),
		lipgloss.JoinVertical(lipgloss.Left,
			uiStyleValue.Render("Both local offline items and a cloud backup exist. Choose how to sync without losing data:"),
			"",
			renderKV(rows),
		),
		uiWarn,
	))

	choice, err := a.promptSelect("How would you like to sync your local offline data with cloud?", []selectOption{
		{
			Value:       "merge",
			Label:       "Merge local & cloud data (recommended)",
			Description: "Keep all unique items from both sides (newest edit wins) and push",
		},
		{
			Value:       "push",
			Label:       "Keep local offline data (overwrite cloud)",
			Description: "Upload your local store to replace the cloud backup",
		},
		{
			Value:       "pull",
			Label:       "Use cloud backup (overwrite local)",
			Description: "Replace your local offline store with the cloud backup",
		},
		{
			Value:       "skip",
			Label:       "Decide later",
			Description: "Keep local store as-is; inspect later with `hihuu sync status`",
		},
	})
	if err != nil {
		if errors.Is(err, ErrPromptCanceled) {
			return nil
		}
		return err
	}

	switch choice {
	case "merge":
		res, err := c.DownloadBackup(ctx)
		if err != nil {
			return fmt.Errorf("download cloud backup for merge: %w", err)
		}
		remotePayload, err := model.ParseBackup([]byte(res.Payload))
		if err != nil {
			return fmt.Errorf("parse cloud backup for merge: %w", err)
		}
		now := a.now().UTC()
		merged := mergeBackupPayloads(localPayload, remotePayload, now)
		if _, _, err := ds.Save(merged, now); err != nil {
			return fmt.Errorf("save merged local store: %w", err)
		}
		return a.runSyncPush(ctx, g, []string{"--force"})

	case "push":
		return a.runSyncPush(ctx, g, []string{"--force"})

	case "pull":
		return a.runSyncPull(ctx, g, []string{"--force"})

	case "skip":
		return nil
	}
	return nil
}

