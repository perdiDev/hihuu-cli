package model

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TaskPriority mirrors hihuu-app's TaskPriority enum stored inside Google Tasks notes.
type TaskPriority string

const (
	TaskPriorityNone   TaskPriority = "none"
	TaskPriorityLow    TaskPriority = "low"
	TaskPriorityMedium TaskPriority = "medium"
	TaskPriorityHigh   TaskPriority = "high"
)

// ParseTaskPriority parses a CLI priority string.
func ParseTaskPriority(s string) (TaskPriority, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none":
		return TaskPriorityNone, nil
	case "low", "p3", "3":
		return TaskPriorityLow, nil
	case "medium", "med", "p2", "2":
		return TaskPriorityMedium, nil
	case "high", "p1", "1":
		return TaskPriorityHigh, nil
	default:
		return TaskPriorityNone, fmt.Errorf("invalid priority %q (expected none|low|medium|high)", s)
	}
}

func (p TaskPriority) Tag() string {
	switch p {
	case TaskPriorityHigh:
		return "[P1]"
	case TaskPriorityMedium:
		return "[P2]"
	case TaskPriorityLow:
		return "[P3]"
	default:
		return ""
	}
}

func (p TaskPriority) SortWeight() int {
	switch p {
	case TaskPriorityHigh:
		return 0
	case TaskPriorityMedium:
		return 1
	case TaskPriorityLow:
		return 2
	default:
		return 3
	}
}

// TaskStatus mirrors hihuu-app's TaskStatus enum.
type TaskStatus string

const (
	TaskStatusTodo       TaskStatus = "todo"
	TaskStatusInProgress TaskStatus = "inProgress"
	TaskStatusBlocked    TaskStatus = "blocked"
	TaskStatusDone       TaskStatus = "done"
)

// ParseTaskStatus parses a CLI status string or Google Tasks tag value.
func ParseTaskStatus(s string) (TaskStatus, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "todo", "to_do", "to-do":
		return TaskStatusTodo, nil
	case "doing", "in_progress", "in-progress", "inprogress", "wip", "progress":
		return TaskStatusInProgress, nil
	case "blocked", "waiting", "hold", "on_hold", "on-hold":
		return TaskStatusBlocked, nil
	case "done", "completed":
		return TaskStatusDone, nil
	default:
		return TaskStatusTodo, fmt.Errorf("invalid status %q (expected todo|doing|blocked|done)", s)
	}
}

func (s TaskStatus) Tag() string {
	switch s {
	case TaskStatusInProgress:
		return "[Status:doing]"
	case TaskStatusBlocked:
		return "[Status:blocked]"
	default:
		return ""
	}
}

// TaskList represents a Google Tasks list.
type TaskList struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Updated string `json:"updated,omitempty"`
}

// TaskItem represents a Google Task enriched with Hihuu metadata tags.
type TaskItem struct {
	ID                  string       `json:"id"`
	TaskListID          string       `json:"taskListId"`
	Title               string       `json:"title"`
	Notes               string       `json:"notes,omitempty"`
	Priority            TaskPriority `json:"priority"`
	Status              TaskStatus   `json:"status"`
	IsCompleted         bool         `json:"isCompleted"`
	Due                 string       `json:"due,omitempty"`     // YYYY-MM-DD
	DueTime             string       `json:"dueTime,omitempty"` // HH:mm
	RecurrenceRaw       string       `json:"recurrence,omitempty"`
	IsStarred           bool         `json:"isStarred,omitempty"`
	RemindBeforeMinutes int          `json:"remindBeforeMinutes,omitempty"`
	Parent              string       `json:"parent,omitempty"`
	Position            string       `json:"position,omitempty"`
	Updated             string       `json:"updated,omitempty"`
	CompletedAt         string       `json:"completedAt,omitempty"`
	Subtasks            []TaskItem   `json:"subtasks,omitempty"`
}

var (
	priorityTagRe   = regexp.MustCompile(`(?i)^\[(P[1-3])\]\s*`)
	statusTagRe     = regexp.MustCompile(`(?i)^\[Status:([a-zA-Z0-9_-]+)\]\s*`)
	timeTagRe       = regexp.MustCompile(`(?i)^\[Time:([01]\d|2[0-3])[.:]([0-5]\d)\]\s*`)
	legacyTimeTagRe = regexp.MustCompile(`^\[T:([01]\d|2[0-3]):([0-5]\d)\]\s*`)
	occurentTagRe   = regexp.MustCompile(`(?i)^\[(?:Occurent|Occurrence|Recurrent):([^\]]+)\]\s*`)
	legacyRepeatRe  = regexp.MustCompile(`^\[R:([1-7](?:,[1-7])*)\]\s*`)
	starredTagRe    = regexp.MustCompile(`^\[S\]\s*`)
	windowTagRe     = regexp.MustCompile(`^\[W:(\d{1,4})\]\s*`)
	validTimeRe     = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)
)

// NormalizeTaskTime normalizes "HH:mm" or "HH.mm" into "HH:mm".
func NormalizeTaskTime(raw string) (string, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, ".", ":"))
	if trimmed == "" {
		return "", nil
	}
	if !validTimeRe.MatchString(trimmed) {
		return "", fmt.Errorf("invalid time %q (expected HH:MM)", raw)
	}
	return trimmed, nil
}

// ParsedTaskNotes holds metadata tags extracted from raw Google Tasks notes.
type ParsedTaskNotes struct {
	Priority            TaskPriority
	Status              TaskStatus
	HasStatus           bool
	DueTime             string
	RecurrenceRaw       string
	IsStarred           bool
	RemindBeforeMinutes int
	CleanNotes          string
}

// ParseTaskNotes extracts Hihuu metadata tags from raw Google Tasks notes,
// matching TaskItemModel.parseTaskNotes in hihuu-app.
func ParseTaskNotes(raw string) ParsedTaskNotes {
	res := ParsedTaskNotes{
		Priority:            TaskPriorityNone,
		Status:              TaskStatusTodo,
		RemindBeforeMinutes: 60,
	}
	if raw == "" {
		return res
	}

	working := strings.TrimLeft(raw, " \t\r\n")
	hasWindow := false

	for range 10 {
		if m := priorityTagRe.FindStringSubmatchIndex(working); m != nil && res.Priority == TaskPriorityNone {
			switch strings.ToUpper(working[m[2]:m[3]]) {
			case "P1":
				res.Priority = TaskPriorityHigh
			case "P2":
				res.Priority = TaskPriorityMedium
			case "P3":
				res.Priority = TaskPriorityLow
			}
			working = strings.TrimLeft(working[m[1]:], " \t\r\n")
			continue
		}

		if m := statusTagRe.FindStringSubmatchIndex(working); m != nil && !res.HasStatus {
			if st, err := ParseTaskStatus(working[m[2]:m[3]]); err == nil {
				res.Status = st
				res.HasStatus = true
			}
			working = strings.TrimLeft(working[m[1]:], " \t\r\n")
			continue
		}

		if m := timeTagRe.FindStringSubmatchIndex(working); m != nil && res.DueTime == "" {
			res.DueTime = working[m[2]:m[3]] + ":" + working[m[4]:m[5]]
			working = strings.TrimLeft(working[m[1]:], " \t\r\n")
			continue
		}

		if m := legacyTimeTagRe.FindStringSubmatchIndex(working); m != nil && res.DueTime == "" {
			res.DueTime = working[m[2]:m[3]] + ":" + working[m[4]:m[5]]
			working = strings.TrimLeft(working[m[1]:], " \t\r\n")
			continue
		}

		if m := occurentTagRe.FindStringSubmatchIndex(working); m != nil && res.RecurrenceRaw == "" {
			res.RecurrenceRaw = strings.TrimSpace(working[m[2]:m[3]])
			working = strings.TrimLeft(working[m[1]:], " \t\r\n")
			continue
		}

		if m := legacyRepeatRe.FindStringSubmatchIndex(working); m != nil && res.RecurrenceRaw == "" {
			res.RecurrenceRaw = "legacy:" + working[m[2]:m[3]]
			working = strings.TrimLeft(working[m[1]:], " \t\r\n")
			continue
		}

		if m := starredTagRe.FindStringIndex(working); m != nil && !res.IsStarred {
			res.IsStarred = true
			working = strings.TrimLeft(working[m[1]:], " \t\r\n")
			continue
		}

		if m := windowTagRe.FindStringSubmatchIndex(working); m != nil && !hasWindow {
			if v, err := strconv.Atoi(working[m[2]:m[3]]); err == nil && v >= 0 {
				res.RemindBeforeMinutes = v
				hasWindow = true
			}
			working = strings.TrimLeft(working[m[1]:], " \t\r\n")
			continue
		}

		break
	}

	res.CleanNotes = working
	return res
}

// ComposeTaskNotes encodes Hihuu metadata tags and user notes into Google Tasks notes,
// matching TaskItemModel.composeTaskNotes in hihuu-app.
func ComposeTaskNotes(t TaskItem) string {
	var header []string
	if tag := t.Priority.Tag(); tag != "" {
		header = append(header, tag)
	}
	if !t.IsCompleted {
		if tag := t.Status.Tag(); tag != "" {
			header = append(header, tag)
		}
	}
	if t.IsStarred {
		header = append(header, "[S]")
		if t.RemindBeforeMinutes >= 0 && t.RemindBeforeMinutes != 60 && t.RemindBeforeMinutes != 0 {
			header = append(header, fmt.Sprintf("[W:%d]", t.RemindBeforeMinutes))
		}
	}

	var lines []string
	if len(header) > 0 {
		lines = append(lines, strings.Join(header, " "))
	}
	if t.DueTime != "" {
		lines = append(lines, "[Time:"+strings.ReplaceAll(t.DueTime, ":", ".")+"]")
	}
	if rec := strings.TrimSpace(t.RecurrenceRaw); rec != "" {
		if after, ok := strings.CutPrefix(rec, "legacy:"); ok {
			lines = append(lines, "[R:"+after+"]")
		} else {
			lines = append(lines, "[Occurent:"+rec+"]")
		}
	}
	if trimmed := strings.TrimSpace(t.Notes); trimmed != "" {
		lines = append(lines, trimmed)
	}
	return strings.Join(lines, "\n")
}

// FormatTaskDueRFC3339 converts a YYYY-MM-DD date string to Google Tasks RFC3339 due timestamp.
func FormatTaskDueRFC3339(dateKey string) (string, error) {
	trimmed := strings.TrimSpace(dateKey)
	if trimmed == "" {
		return "", nil
	}
	if !ValidDateKey(trimmed) {
		return "", fmt.Errorf("invalid due date %q (expected YYYY-MM-DD)", dateKey)
	}
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid due date %q: %w", dateKey, err)
	}
	return t.UTC().Format(time.RFC3339), nil
}

// ExtractDateKey returns the YYYY-MM-DD prefix of an RFC3339 timestamp, or "".
func ExtractDateKey(rfc3339 string) string {
	trimmed := strings.TrimSpace(rfc3339)
	if len(trimmed) >= 10 && ValidDateKey(trimmed[:10]) {
		return trimmed[:10]
	}
	return ""
}

// BuildTaskHierarchy groups flat tasks into roots with nested subtasks,
// sorted matching GoogleTasksService.buildHierarchy in hihuu-app.
func BuildTaskHierarchy(flat []TaskItem) []TaskItem {
	children := make(map[string][]TaskItem)
	roots := make([]TaskItem, 0, len(flat))

	for _, t := range flat {
		if t.Parent != "" {
			children[t.Parent] = append(children[t.Parent], t)
		} else {
			roots = append(roots, t)
		}
	}

	slices.SortFunc(roots, func(a, b TaskItem) int {
		if a.IsCompleted != b.IsCompleted {
			if a.IsCompleted {
				return 1
			}
			return -1
		}
		if a.Priority.SortWeight() != b.Priority.SortWeight() {
			return a.Priority.SortWeight() - b.Priority.SortWeight()
		}
		if a.Due != b.Due {
			if a.Due == "" {
				return 1
			}
			if b.Due == "" {
				return -1
			}
			return strings.Compare(a.Due, b.Due)
		}
		return strings.Compare(a.Position, b.Position)
	})

	for i := range roots {
		if kids, ok := children[roots[i].ID]; ok {
			slices.SortFunc(kids, func(a, b TaskItem) int {
				return strings.Compare(a.Position, b.Position)
			})
			roots[i].Subtasks = kids
		}
	}
	return roots
}
