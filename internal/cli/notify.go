package cli

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// desktopNotifyFn is overridable in tests so unit tests never trigger OS popups.
var desktopNotifyFn = defaultSendDesktopNotification

func sendDesktopNotification(title, body string) {
	if desktopNotifyFn != nil {
		desktopNotifyFn(title, body)
	}
}

func defaultSendDesktopNotification(title, body string) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" && body == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	switch runtime.GOOS {
	case "darwin":
		if path, err := exec.LookPath("osascript"); err == nil {
			esc := func(s string) string {
				s = strings.ReplaceAll(s, `\`, `\\`)
				return strings.ReplaceAll(s, `"`, `\"`)
			}
			script := fmt.Sprintf(`display notification "%s" with title "%s"`, esc(body), esc(title))
			_ = exec.CommandContext(ctx, path, "-e", script).Run()
		}
	case "linux":
		if path, err := exec.LookPath("notify-send"); err == nil {
			_ = exec.CommandContext(ctx, path, title, body).Run()
		}
	case "windows":
		if path, err := exec.LookPath("powershell"); err == nil {
			esc := func(s string) string {
				return strings.ReplaceAll(s, "'", "''")
			}
			ps := fmt.Sprintf(
				"[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null; "+
					"$t = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02); "+
					"$n = $t.GetElementsByTagName('text'); $n.Item(0).AppendChild($t.CreateTextNode('%s')) | Out-Null; "+
					"$n.Item(1).AppendChild($t.CreateTextNode('%s')) | Out-Null; "+
					"[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('hihuu-cli').Show([Windows.UI.Notifications.ToastNotification]::new($t))",
				esc(title), esc(body),
			)
			_ = exec.CommandContext(ctx, path, "-NoProfile", "-Command", ps).Run()
		}
	}
}
