package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

const defaultReleaseAPIURL = "https://api.github.com/repos/perdidev/hihuu-cli/releases/latest"

type githubRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	HTMLURL     string `json:"html_url"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
}

type updateCheckResult struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	PublishedAt     string `json:"publishedAt,omitempty"`
}

func parseSemverParts(v string) ([3]int, bool) {
	v = strings.TrimSpace(strings.TrimPrefix(v, "v"))
	if idx := strings.IndexAny(v, "-+"); idx != -1 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

func isNewerVersion(current, latest string) bool {
	l, okL := parseSemverParts(latest)
	if !okL {
		return false
	}
	c, okC := parseSemverParts(current)
	if !okC {
		// Dev/untagged builds always report a release as newer if valid semver.
		return strings.TrimSpace(current) != strings.TrimSpace(latest)
	}
	for i := 0; i < 3; i++ {
		if l[i] > c[i] {
			return true
		}
		if l[i] < c[i] {
			return false
		}
	}
	return false
}

func (a *App) fetchLatestRelease(ctx context.Context) (githubRelease, error) {
	endpoint := strings.TrimSpace(a.ReleaseAPIURL)
	if endpoint == "" {
		endpoint = defaultReleaseAPIURL
	}
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return githubRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "hihuu-cli/"+a.Version)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return githubRelease{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return githubRelease{}, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return githubRelease{}, errors.New("no published GitHub releases found yet")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return githubRelease{}, fmt.Errorf("release check failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var rel githubRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return githubRelease{}, fmt.Errorf("decode release metadata: %w", err)
	}
	return rel, nil
}

func (a *App) runUpdate(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	fs.Usage = func() {
		a.printHelp(helpSpec{
			Command: "hihuu update",
			Summary: "Check for newer hihuu-cli releases on GitHub.",
			Usage:   "hihuu update [flags]",
			Flags: []helpItem{
				{"--check", "Only check and report whether an update is available (default)"},
			},
			Examples: []string{
				"hihuu update",
				"hihuu version --check",
				"hihuu --json update",
			},
		})
	}
	var checkOnly bool
	fs.BoolVar(&checkOnly, "check", true, "Check for newer releases")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	_ = checkOnly

	rel, err := a.fetchLatestRelease(ctx)
	if err != nil {
		return err
	}

	res := updateCheckResult{
		CurrentVersion:  a.Version,
		LatestVersion:   rel.TagName,
		UpdateAvailable: isNewerVersion(a.Version, rel.TagName),
		ReleaseURL:      rel.HTMLURL,
		PublishedAt:     rel.PublishedAt,
	}

	if g.jsonOutput {
		return a.writeJSON(res)
	}

	rows := [][2]string{
		{"Current", uiStyleValue.Render(res.CurrentVersion)},
		{"Latest", uiStyleValue.Render(res.LatestVersion)},
	}
	if res.ReleaseURL != "" {
		rows = append(rows, [2]string{"Release", uiStyleCmd.Render(res.ReleaseURL)})
	}

	badge := renderBadge("UP TO DATE", uiSuccess)
	borderColor := uiSuccess
	blocks := []string{renderKV(rows)}

	if res.UpdateAvailable {
		badge = renderBadge("UPDATE AVAILABLE", uiWarn)
		borderColor = uiWarn
		hints := []string{
			"Upgrade via Go: " + formatCommand("go install github.com/perdidev/hihuu-cli/cmd/hihuu@latest"),
		}
		if res.ReleaseURL != "" {
			hints = append(hints, "Or download prebuilt binary: "+res.ReleaseURL)
		}
		blocks = append(blocks, "", renderHintBox("How to upgrade", hints, uiWarn))
	}

	fmt.Fprintln(a.Stdout, renderCard("hihuu-cli Update Check", badge, lipgloss.JoinVertical(lipgloss.Left, blocks...), borderColor))
	return nil
}
