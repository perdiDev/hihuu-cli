package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/perdidev/hihuu-cli/internal/gcal"
	"github.com/perdidev/hihuu-cli/internal/model"
)

func (a *App) calendarClient(ctx context.Context, g globalOpts) (*gcal.Client, error) {
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return nil, err
	}
	tok, err := c.GoogleAccessToken(ctx, model.GoogleTokenRequest{
		Scopes: []string{gcal.CalendarReadOnlyScope},
	})
	if err != nil {
		return nil, fmt.Errorf("fetch Google access token for Calendar: %w", err)
	}
	if strings.TrimSpace(tok.AccessToken) == "" {
		return nil, errors.New("backend returned empty Google access token; run `hihuu integrations authorize google_calendar`")
	}
	if a.NewCalendarClient != nil {
		return a.NewCalendarClient(tok.AccessToken), nil
	}
	return gcal.New(tok.AccessToken, gcal.WithUserAgent("hihuu-cli/"+a.Version)), nil
}

func (a *App) runCalendar(ctx context.Context, g globalOpts, args []string) error {
	if len(args) == 0 {
		return a.runCalendarList(ctx, g, 1, nil)
	}
	switch args[0] {
	case "help", "-h", "--help":
		a.printHelp(helpSpec{
			Command: "hihuu cal",
			Summary: "View Google Calendar agenda synced with Hihuu.",
			Usage:   "hihuu cal [subcommand] [flags]",
			Groups: []helpGroup{{
				Title: "Subcommands",
				Items: []helpItem{
					{"today", "Show today's calendar events (default)"},
					{"week", "Show upcoming 7-day agenda"},
				},
			}},
			Flags: []helpItem{
				{"--days <n>", "Number of days to fetch (default: 1 for today, 7 for week)"},
				{"--calendar <id>", "Calendar ID (default: primary)"},
			},
			Examples: []string{
				"hihuu cal",
				"hihuu cal today",
				"hihuu cal week",
				"hihuu cal week --days 14",
				"hihuu --json cal today",
			},
		})
		return nil
	case "today":
		return a.runCalendarList(ctx, g, 1, args[1:])
	case "week", "agenda", "list":
		return a.runCalendarList(ctx, g, 7, args[1:])
	default:
		if strings.HasPrefix(args[0], "-") {
			return a.runCalendarList(ctx, g, 1, args)
		}
		return fmt.Errorf("unknown cal subcommand %q (expected today|week)", args[0])
	}
}

func formatEventTimeRange(ev gcal.Event, loc *time.Location) string {
	if ev.AllDay {
		return uiStyleAccentOrCmd("All day")
	}
	start := ev.Start.In(loc).Format("15:04")
	if !ev.End.IsZero() {
		return fmt.Sprintf("%s–%s", start, ev.End.In(loc).Format("15:04"))
	}
	return start
}

func uiStyleAccentOrCmd(s string) string {
	return uiStyleCmd.Render(s)
}

func (a *App) runCalendarList(ctx context.Context, g globalOpts, defaultDays int, args []string) error {
	fs := flag.NewFlagSet("cal", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var days int
	var calID string
	fs.IntVar(&days, "days", defaultDays, "Number of days to fetch")
	fs.StringVar(&calID, "calendar", "primary", "Google Calendar ID")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if days < 1 {
		days = 1
	}

	cc, err := a.calendarClient(ctx, g)
	if err != nil {
		return err
	}

	now := a.now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	endTime := startOfDay.AddDate(0, 0, days)

	events, err := cc.ListEvents(ctx, calID, startOfDay, endTime)
	if err != nil {
		return err
	}

	if g.jsonOutput {
		return a.writeJSON(events)
	}
	if len(events) == 0 {
		label := "today"
		if days > 1 {
			label = fmt.Sprintf("the next %d days", days)
		}
		fmt.Fprintf(a.Stdout, "%s\n", uiStyleMuted.Render("No calendar events scheduled for "+label+"."))
		return nil
	}

	rows := make([][]string, 0, len(events))
	for _, ev := range events {
		locCell := uiStyleMuted.Render("-")
		if ev.Location != "" {
			locCell = uiStyleMuted.Render(truncate(ev.Location, 28))
		}
		rows = append(rows, []string{
			uiStyleMuted.Render(ev.DateKey),
			formatEventTimeRange(ev, now.Location()),
			uiStyleValue.Render(truncate(ev.Summary, 44)),
			locCell,
		})
	}
	fmt.Fprintln(a.Stdout, renderStyledTable([]string{"DATE", "TIME", "EVENT", "LOCATION"}, rows))
	return nil
}
