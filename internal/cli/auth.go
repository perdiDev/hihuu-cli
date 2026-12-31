package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/perdidev/hihuu-cli/internal/auth"
	"github.com/perdidev/hihuu-cli/internal/config"
	"github.com/perdidev/hihuu-cli/internal/model"
)

func (a *App) runAuth(ctx context.Context, g globalOpts, args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.printHelp(helpSpec{
			Command: "auth",
			Summary: "Authenticate and manage Hihuu sessions.",
			Usage:   "hihuu auth <subcommand> [flags]",
			Groups: []helpGroup{
				{
					Title: "Subcommands",
					Items: []helpItem{
						{"login", "Sign in via browser, device code, or session token"},
						{"status", "Check current login and Google connection status"},
						{"profile", "View or update your profile nickname"},
						{"google-token", "Inspect or refresh Google OAuth access token"},
						{"sessions", "List active sessions across devices"},
						{"revoke <id>", "Revoke a specific session by ID"},
						{"logout", "Sign out of this device or --all-devices"},
					},
				},
			},
			Examples: []string{
				"hihuu auth login",
				"hihuu auth login --device",
				"hihuu auth status",
			},
			FooterHint: `Run "hihuu auth <subcommand> --help" to see all flags for a subcommand.`,
		})
		return nil
	}

	switch args[0] {
	case "login":
		return a.runAuthLogin(ctx, g, args[1:])
	case "status":
		return a.runAuthStatus(ctx, g)
	case "profile":
		return a.runAuthProfile(ctx, g, args[1:])
	case "google-token":
		return a.runAuthGoogleToken(ctx, g, args[1:])
	case "sessions":
		return a.runAuthSessions(ctx, g)
	case "revoke":
		return a.runAuthRevoke(ctx, g, args[1:])
	case "logout":
		return a.runAuthLogout(ctx, g, args[1:])
	default:
		return fmt.Errorf("unknown auth subcommand %q", args[0])
	}
}

func (a *App) runAuthLogin(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("auth login", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var noBrowser, deviceFlow, directGoogle bool
	var port int
	var directToken, deviceName, clientID string
	fs.BoolVar(&deviceFlow, "device", false, "Sign in with a short pairing code (best for SSH/headless/phone)")
	fs.BoolVar(&noBrowser, "no-browser", false, "Do not open browser automatically (uses device code flow by default)")
	fs.BoolVar(&directGoogle, "direct-google", false, "Use legacy direct Google OAuth loopback (requires --google-client-id)")
	fs.IntVar(&port, "port", 0, "Local loopback port for OAuth callback (0 = random)")
	fs.StringVar(&directToken, "token", "", "Authenticate using an existing hhu_ session token")
	fs.StringVar(&deviceName, "device-name", "", "Device name for this CLI session")
	fs.StringVar(&clientID, "google-client-id", "", "Google OAuth Web Client ID override (for --direct-google)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	cfg, err := a.loadConfig(g)
	if err != nil {
		return err
	}

	// Direct token import flow (useful for headless CI or existing sessions).
	if tok := strings.TrimSpace(directToken); tok != "" {
		c := a.NewClient(cfg.APIURL, tok)
		me, err := c.Me(ctx)
		if err != nil {
			return fmt.Errorf("verify token: %w", err)
		}
		creds := config.Credentials{
			SessionToken: tok,
			SessionID:    me.Session.ID,
			UserID:       me.User.ID,
			Email:        me.User.Email,
			ExpiresAt:    me.Session.ExpiresAt,
		}
		if err := a.Store.SaveCredentials(creds); err != nil {
			return err
		}
		if g.jsonOutput {
			return a.writeJSON(me)
		}
		rows := [][2]string{
			{"Email", uiStyleValue.Render(me.User.Email)},
			{"Session ID", uiStyleValue.Render(me.Session.ID)},
			{"Expires At", uiStyleValue.Render(formatUnix(me.Session.ExpiresAt))},
		}
		fmt.Fprintln(a.Stdout, renderCard("Signed In", renderBadge("ACTIVE", uiSuccess), renderKV(rows), uiSuccess))
		return nil
	}

	if strings.TrimSpace(deviceName) == "" {
		deviceName = cfg.DeviceName
	}
	if strings.TrimSpace(deviceName) == "" {
		deviceName = config.DefaultDeviceName()
	}

	c := a.NewClient(cfg.APIURL, "")

	// Device code flow (explicit --device, or --no-browser without --direct-google).
	if deviceFlow || (noBrowser && !directGoogle) {
		return a.loginWithDeviceCode(ctx, g, c, deviceName, noBrowser)
	}

	// Default: backend-mediated web callback flow (no GOOGLE_CLIENT_ID needed in CLI).
	if !directGoogle {
		loginCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()

		exchangeCode, err := auth.AuthorizeWebCallback(loginCtx, auth.WebCallbackOptions{
			APIURL:     cfg.APIURL,
			DeviceName: deviceName,
			Port:       port,
			NoBrowser:  noBrowser,
			OnAuthURL: func(u string) {
				body := lipgloss.JoinVertical(lipgloss.Left,
					uiStyleValue.Render("Open this URL in your browser to sign in to Hihuu:"),
					uiStyleCmd.Render(u),
					"",
					uiStyleMuted.Render("Waiting for browser callback..."),
				)
				fmt.Fprintln(a.Stderr, renderCard("Browser Sign-In", renderBadge("AUTH", uiPrimary), body, uiPrimary))
			},
		})
		if err != nil {
			return err
		}
		authRes, err := c.ExchangeCLICode(ctx, exchangeCode)
		if err != nil {
			return err
		}
		return a.saveAndPrintCLISession(ctx, g, authRes.SessionToken, authRes.Session, authRes.User, authRes.GrantedScopes)
	}

	// Legacy direct Google OAuth loopback flow (--direct-google).
	if strings.TrimSpace(clientID) == "" {
		clientID = cfg.GoogleClientID
	}

	loginCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	res, err := auth.AuthorizeLoopback(loginCtx, auth.LoopbackOptions{
		ClientID:  clientID,
		Port:      port,
		NoBrowser: noBrowser,
		OnAuthURL: func(u string) {
			fmt.Fprintf(a.Stderr, "Open this URL to sign in with Google:\n  %s\n\nWaiting for callback...\n", u)
		},
	})
	if err != nil {
		return err
	}

	authRes, err := c.AuthenticateWithGoogle(ctx, model.GoogleAuthRequest{
		ServerAuthCode: res.Code,
		RedirectURI:    res.RedirectURI,
		ClientType:     model.ClientTypeCLI,
		DeviceName:     deviceName,
	})
	if err != nil {
		return err
	}
	return a.saveAndPrintCLISession(ctx, g, authRes.SessionToken, authRes.Session, authRes.User, authRes.GrantedScopes)
}

func (a *App) loginWithDeviceCode(ctx context.Context, g globalOpts, c interface {
	StartDeviceAuth(context.Context, string) (*model.CLIDeviceAuthResponse, error)
	PollDeviceAuth(context.Context, string) (*model.CLIDevicePollResponse, error)
}, deviceName string, noBrowser bool) error {
	dev, err := c.StartDeviceAuth(ctx, deviceName)
	if err != nil {
		return err
	}

	body := lipgloss.JoinVertical(lipgloss.Left,
		uiStyleValue.Render("Open this URL in any browser:"),
		uiStyleCmd.Render(dev.VerificationURL),
		"",
		uiStyleLabel.Render("Enter pairing code:"),
		uiStyleCodeBox.Render(dev.UserCode),
		"",
		uiStyleMuted.Render("Waiting for approval..."),
	)
	fmt.Fprintln(a.Stderr, renderCard("Device Sign-In", renderBadge("PAIRING", uiPrimary), body, uiPrimary))
	if !noBrowser {
		_ = auth.OpenBrowser(dev.VerificationURLComplete)
	}

	interval := time.Duration(dev.Interval) * time.Second
	if interval <= 0 {
		interval = 3 * time.Second
	}
	timeout := time.Duration(dev.ExpiresIn) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	deadline := time.Now().Add(timeout)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("device login cancelled: %w", ctx.Err())
		case <-ticker.C:
			if time.Now().After(deadline) {
				return errors.New("device code expired: please run `hihuu auth login --device` again")
			}
			poll, err := c.PollDeviceAuth(ctx, dev.DeviceCode)
			if err != nil {
				return err
			}
			switch poll.Status {
			case "pending":
				continue
			case "approved":
				return a.saveAndPrintCLISession(ctx, g, poll.SessionToken, poll.Session, poll.User, poll.GrantedScopes)
			default:
				return errors.New("device code expired or invalid: please run `hihuu auth login --device` again")
			}
		}
	}
}

func (a *App) saveAndPrintCLISession(
	ctx context.Context,
	g globalOpts,
	sessionToken string,
	session model.SessionInfo,
	user model.UserProfile,
	grantedScopes []string,
) error {
	creds := config.Credentials{
		SessionToken: sessionToken,
		SessionID:    session.ID,
		UserID:       user.ID,
		Email:        user.Email,
		ExpiresAt:    session.ExpiresAt,
	}
	if err := a.Store.SaveCredentials(creds); err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(map[string]any{
			"user":          user,
			"session":       session,
			"grantedScopes": grantedScopes,
		})
	}
	rel, _, _ := formatRelativeExpiry(session.ExpiresAt, a.now())
	rows := [][2]string{
		{"Email", uiStyleValue.Render(user.Email)},
		{"Session ID", uiStyleValue.Render(session.ID)},
		{"Expires At", uiStyleValue.Render(fmt.Sprintf("%s (%s)", formatUnix(session.ExpiresAt), rel))},
		{"Granted Scopes", uiStyleValue.Render(fmt.Sprintf("%d", len(grantedScopes)))},
	}
	hints := []string{
		"Check your full status anytime with " + formatCommand("hihuu auth status"),
		"Download your cloud data with " + formatCommand("hihuu sync pull"),
	}
	body := lipgloss.JoinVertical(lipgloss.Left, renderKV(rows), "", renderHintBox("Next steps", hints, uiSuccess))
	fmt.Fprintln(a.Stdout, renderCard("Signed In", renderBadge("ACTIVE", uiSuccess), body, uiSuccess))
	if a.isInteractive(g) {
		if ds, err := a.dataStore(); err == nil && ds.Exists() {
			if p, err := ds.Load(); err == nil && localPayloadHasData(p) {
				if recErr := a.reconcilePostLoginSync(ctx, g, ds); recErr != nil && !errors.Is(recErr, ErrPromptCanceled) {
					fmt.Fprintln(a.Stderr, FormatError(recErr))
				}
			}
		}
	}
	return nil
}

func (a *App) promptInteractiveLogin(ctx context.Context, g globalOpts) error {
	choice, err := a.promptSelect("How would you like to sign in now?", []selectOption{
		{Value: "browser", Label: "Sign in with browser", Description: "recommended (hihuu auth login)"},
		{Value: "device", Label: "Sign in with pairing code", Description: "best for SSH / headless / phone"},
		{Value: "token", Label: "Paste existing session token", Description: "hhu_... token"},
		{Value: "skip", Label: "Not now", Description: "exit without signing in"},
	})
	if err != nil {
		if errors.Is(err, ErrPromptCanceled) {
			return nil
		}
		return err
	}
	switch choice {
	case "browser":
		return a.runAuthLogin(ctx, g, nil)
	case "device":
		return a.runAuthLogin(ctx, g, []string{"--device"})
	case "token":
		tok, err := a.promptText("Paste your hhu_ session token", "hhu_...", "", true)
		if err != nil {
			if errors.Is(err, ErrPromptCanceled) {
				return nil
			}
			return err
		}
		if tok == "" {
			return errors.New("token cannot be empty")
		}
		return a.runAuthLogin(ctx, g, []string{"--token", tok})
	default:
		return nil
	}
}

func (a *App) runAuthStatus(ctx context.Context, g globalOpts) error {
	c, cfg, err := a.apiClient(g, true)
	if err != nil {
		if g.jsonOutput || !isAuthNotFoundError(err) {
			return err
		}
		body := lipgloss.JoinVertical(lipgloss.Left,
			uiStyleValue.Render("You are not logged in to Hihuu yet."),
			renderKV([][2]string{
				{"API URL", uiStyleValue.Render(cfg.APIURL)},
				{"Auth", uiStyleWarn.Render("not signed in")},
			}),
			"",
			renderHintBox("How to fix", []string{
				"Sign in via browser: " + formatCommand("hihuu auth login"),
				"Sign in via pairing code (SSH/headless): " + formatCommand("hihuu auth login --device"),
				"Import an existing token: " + formatCommand("hihuu auth login --token <hhu_token>"),
			}, uiWarn),
		)
		fmt.Fprintln(a.Stdout, renderCard("Auth Status", renderBadge("NOT LOGGED IN", uiWarn), body, uiWarn))
		if a.isInteractive(g) {
			return a.promptInteractiveLogin(ctx, g)
		}
		return nil
	}
	me, err := c.Me(ctx)
	if err != nil {
		if g.jsonOutput || !isUnauthorizedError(err) {
			return err
		}
		body := lipgloss.JoinVertical(lipgloss.Left,
			uiStyleValue.Render("Your saved session is invalid or has expired."),
			renderKV([][2]string{
				{"API URL", uiStyleValue.Render(cfg.APIURL)},
				{"Auth", uiStyleDanger.Render("session expired")},
			}),
			"",
			renderHintBox("How to fix", []string{
				"Sign in again: " + formatCommand("hihuu auth login"),
				"Or sign in with pairing code: " + formatCommand("hihuu auth login --device"),
			}, uiWarn),
		)
		fmt.Fprintln(a.Stdout, renderCard("Auth Status", renderBadge("EXPIRED", uiDanger), body, uiDanger))
		if a.isInteractive(g) {
			return a.promptInteractiveLogin(ctx, g)
		}
		return ErrAlreadyRendered{Err: err}
	}
	if g.jsonOutput {
		return a.writeJSON(me)
	}
	name := "-"
	hasNickname := false
	if me.User.Nickname != nil && strings.TrimSpace(*me.User.Nickname) != "" {
		name = *me.User.Nickname
		hasNickname = true
	} else if me.User.DisplayName != nil && strings.TrimSpace(*me.User.DisplayName) != "" {
		name = *me.User.DisplayName
	}

	rel, expired, soon := formatRelativeExpiry(me.Session.ExpiresAt, a.now())
	badge := renderBadge("ACTIVE", uiSuccess)
	borderColor := uiSuccess
	expiresDisplay := fmt.Sprintf("%s (%s)", formatUnix(me.Session.ExpiresAt), rel)
	if expired {
		badge = renderBadge("EXPIRED", uiDanger)
		borderColor = uiDanger
		expiresDisplay = uiStyleDanger.Render(expiresDisplay)
	} else if soon {
		badge = renderBadge("EXPIRING SOON", uiWarn)
		borderColor = uiWarn
		expiresDisplay = uiStyleWarn.Render(expiresDisplay)
	}

	googleStatus := uiStyleWarn.Render("✗ Not connected")
	if me.HasGoogleConnection {
		googleStatus = uiStyleSuccess.Render("✓ Connected")
	}

	rows := [][2]string{
		{"Email", uiStyleValue.Render(me.User.Email)},
		{"Name", uiStyleValue.Render(name)},
		{"Session ID", uiStyleValue.Render(fmt.Sprintf("%s (%s)", me.Session.ID, me.Session.ClientType))},
		{"Expires At", expiresDisplay},
		{"Google Connected", googleStatus},
		{"Granted Scopes", uiStyleValue.Render(fmt.Sprintf("%d", len(me.GrantedScopes)))},
	}

	var hints []string
	if expired || soon {
		hints = append(hints, "Refresh your session with "+formatCommand("hihuu auth login"))
	}
	if !me.HasGoogleConnection {
		hints = append(hints, "Connect Google Tasks/OAuth by running "+formatCommand("hihuu auth login"))
	}
	if !hasNickname {
		hints = append(hints, "Set a custom nickname with "+formatCommand(`hihuu auth profile --nickname "YourName"`))
	}
	if a.Data != nil {
		if !a.Data.Exists() {
			hints = append(hints, "Download your cloud backup with "+formatCommand("hihuu sync pull"))
		} else if dirty, _, _, derr := a.Data.IsDirty(); derr == nil && dirty {
			hints = append(hints, "You have unsynced local changes — run "+formatCommand("hihuu sync push"))
		}
	}

	sections := []string{renderKV(rows)}
	if len(hints) > 0 {
		sections = append(sections, "", renderHintBox("Suggestions", hints, uiAccent))
	}
	_, err = fmt.Fprintln(a.Stdout, renderCard("Auth Status", badge, lipgloss.JoinVertical(lipgloss.Left, sections...), borderColor))
	return err
}

func (a *App) runAuthSessions(ctx context.Context, g globalOpts) error {
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	sessions, err := c.ListSessions(ctx)
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(sessions)
	}
	if len(sessions) == 0 {
		fmt.Fprintln(a.Stdout, uiStyleMuted.Render("No active sessions found."))
		return nil
	}
	rows := make([][]string, 0, len(sessions))
	for _, s := range sessions {
		dev := uiStyleMuted.Render("-")
		if s.DeviceName != nil && strings.TrimSpace(*s.DeviceName) != "" {
			dev = *s.DeviceName
		}
		cur := uiStyleMuted.Render("active")
		if s.IsCurrent {
			cur = uiStyleSuccess.Render("● current")
		}
		rows = append(rows, []string{
			uiStyleMuted.Render(s.ID),
			string(s.ClientType),
			dev,
			formatUnix(s.LastUsedAt),
			formatUnix(s.ExpiresAt),
			cur,
		})
	}
	fmt.Fprintln(a.Stdout, renderStyledTable([]string{"ID", "CLIENT", "DEVICE", "LAST USED", "EXPIRES", "STATUS"}, rows))
	return nil
}

func (a *App) runAuthRevoke(ctx context.Context, g globalOpts, args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("usage: hihuu auth revoke <session-id>")
	}
	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}
	if err := c.RevokeSession(ctx, args[0]); err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(map[string]any{"revoked": true, "sessionId": args[0]})
	}
	fmt.Fprintln(a.Stdout, renderCard("Session Revoked", renderBadge("REVOKED", uiSuccess),
		renderKV([][2]string{{"Session ID", uiStyleValue.Render(args[0])}}), uiSuccess))
	return nil
}

func (a *App) runAuthLogout(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("auth logout", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var allDevices, revokeGoogle bool
	fs.BoolVar(&allDevices, "all-devices", false, "Sign out all active sessions for this account")
	fs.BoolVar(&revokeGoogle, "revoke-google", false, "Also revoke stored Google OAuth refresh token")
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
	res, err := c.Logout(ctx, model.LogoutRequest{
		AllDevices:   allDevices,
		RevokeGoogle: revokeGoogle,
	})
	if err != nil {
		return err
	}
	if err := a.Store.DeleteCredentials(); err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}
	msg := "Signed out and cleared local credentials."
	if allDevices {
		msg = "Signed out across all devices and cleared local credentials."
	}
	hints := []string{"Sign back in anytime with " + formatCommand("hihuu auth login")}
	body := lipgloss.JoinVertical(lipgloss.Left, uiStyleValue.Render(msg), "", renderHintBox("Next steps", hints, uiAccent))
	fmt.Fprintln(a.Stdout, renderCard("Signed Out", renderBadge("LOGGED OUT", uiMuted), body, uiSubtle))
	return nil
}

func (a *App) runAuthProfile(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("auth profile", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var nickname string
	var clearNickname bool
	fs.StringVar(&nickname, "nickname", "", "Set display nickname")
	fs.BoolVar(&clearNickname, "clear-nickname", false, "Clear custom nickname")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	c, _, err := a.apiClient(g, true)
	if err != nil {
		return err
	}

	var user *model.UserProfile
	if setFlags["nickname"] || clearNickname {
		var nickPtr *string
		if !clearNickname {
			trimmed := strings.TrimSpace(nickname)
			nickPtr = &trimmed
		}
		user, err = c.UpdateProfile(ctx, model.UpdateProfileRequest{Nickname: nickPtr})
		if err != nil {
			return err
		}
	} else {
		me, err := c.Me(ctx)
		if err != nil {
			return err
		}
		user = &me.User
	}

	if g.jsonOutput {
		return a.writeJSON(user)
	}
	displayName := "-"
	if user.DisplayName != nil && *user.DisplayName != "" {
		displayName = *user.DisplayName
	}
	nickVal := uiStyleMuted.Render("(not set)")
	if user.Nickname != nil && *user.Nickname != "" {
		nickVal = uiStyleValue.Render(*user.Nickname)
	}
	rows := [][2]string{
		{"ID", uiStyleValue.Render(user.ID)},
		{"Email", uiStyleValue.Render(user.Email)},
		{"Display Name", uiStyleValue.Render(displayName)},
		{"Nickname", nickVal},
	}
	badge := renderBadge("PROFILE", uiPrimary)
	borderColor := uiPrimary
	if setFlags["nickname"] || clearNickname {
		badge = renderBadge("UPDATED", uiSuccess)
		borderColor = uiSuccess
	}
	fmt.Fprintln(a.Stdout, renderCard("User Profile", badge, renderKV(rows), borderColor))

	if !setFlags["nickname"] && !clearNickname && a.isInteractive(g) {
		update, err := a.promptConfirm("Update your nickname now?", false)
		if err == nil && update {
			cur := ""
			if user.Nickname != nil {
				cur = *user.Nickname
			}
			newNick, err := a.promptText("New nickname (leave empty to clear)", "Perdi", cur, false)
			if err != nil {
				if errors.Is(err, ErrPromptCanceled) {
					return nil
				}
				return err
			}
			var nickPtr *string
			if newNick != "" {
				nickPtr = &newNick
			}
			updated, err := c.UpdateProfile(ctx, model.UpdateProfileRequest{Nickname: nickPtr})
			if err != nil {
				return err
			}
			updatedVal := uiStyleMuted.Render("(cleared)")
			if updated.Nickname != nil && *updated.Nickname != "" {
				updatedVal = uiStyleSuccess.Render(*updated.Nickname)
			}
			fmt.Fprintln(a.Stdout, renderCard("Profile Updated", renderBadge("SAVED", uiSuccess),
				renderKV([][2]string{{"Nickname", updatedVal}}), uiSuccess))
		}
	}
	return nil
}

func (a *App) runAuthGoogleToken(ctx context.Context, g globalOpts, args []string) error {
	fs := flag.NewFlagSet("auth google-token", flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	var scopesCSV string
	var forceRefresh bool
	fs.StringVar(&scopesCSV, "scopes", "", "Comma-separated required Google OAuth scopes")
	fs.BoolVar(&forceRefresh, "force-refresh", false, "Force refresh of cached Google access token")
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
	res, err := c.GoogleAccessToken(ctx, model.GoogleTokenRequest{
		Scopes:       parseCSVTags(scopesCSV),
		ForceRefresh: forceRefresh,
	})
	if err != nil {
		return err
	}
	if g.jsonOutput {
		return a.writeJSON(res)
	}
	fmt.Fprintf(a.Stdout, "Access Token: %s\n", res.AccessToken)
	fmt.Fprintf(a.Stdout, "Expires At:   %s\n", formatUnix(res.ExpiresAt))
	fmt.Fprintf(a.Stdout, "Cached:       %t\n", res.Cached)
	fmt.Fprintf(a.Stdout, "Scopes:       %s\n", strings.Join(res.GrantedScopes, ", "))
	return nil
}
