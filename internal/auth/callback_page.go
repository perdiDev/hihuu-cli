package auth

import (
	"fmt"
	"html"
	"net/http"
)

const callbackPageTemplate = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <title>%s</title>
  <style>
    :root {
      --bg: #fafafa;
      --surface: #ffffff;
      --border: #e4e4e7;
      --text: #09090b;
      --muted: #71717a;
      --subtle: #f4f4f5;
      --accent: %s;
      --accent-bg: %s;
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --bg: #09090b;
        --surface: #111113;
        --border: #27272a;
        --text: #fafafa;
        --muted: #a1a1aa;
        --subtle: #18181b;
        --accent: %s;
        --accent-bg: %s;
      }
    }
    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      padding: 0;
      height: 100%%;
      background: var(--bg);
      color: var(--text);
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
      -webkit-font-smoothing: antialiased;
    }
    body {
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 24px;
    }
    .card {
      width: 100%%;
      max-width: 400px;
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 32px 28px 24px;
      text-align: center;
      box-shadow: 0 1px 2px rgba(0, 0, 0, 0.04);
    }
    .icon {
      width: 40px;
      height: 40px;
      margin: 0 auto 20px;
      border-radius: 10px;
      background: var(--accent-bg);
      color: var(--accent);
      display: flex;
      align-items: center;
      justify-content: center;
    }
    h1 {
      margin: 0 0 8px;
      font-size: 18px;
      font-weight: 600;
      letter-spacing: -0.02em;
      line-height: 1.3;
    }
    p {
      margin: 0;
      font-size: 14px;
      line-height: 1.5;
      color: var(--muted);
    }
    .meta {
      margin-top: 24px;
      padding-top: 16px;
      border-top: 1px solid var(--border);
      display: flex;
      align-items: center;
      justify-content: space-between;
      font-size: 12px;
      color: var(--muted);
    }
    .brand {
      font-weight: 600;
      color: var(--text);
      letter-spacing: -0.01em;
    }
    .detail {
      margin-top: 12px;
      padding: 8px 12px;
      border-radius: 6px;
      background: var(--subtle);
      color: var(--muted);
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 12px;
      word-break: break-word;
    }
  </style>
</head>
<body>
  <main class="card">
    <div class="icon" aria-hidden="true">%s</div>
    <h1>%s</h1>
    <p>%s</p>
    %s
    <div class="meta">
      <span class="brand">hihuu</span>
      <span>CLI authentication</span>
    </div>
  </main>
</body>
</html>`

const (
	checkIconSVG = `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>`
	errorIconSVG = `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>`
)

func writeCallbackSuccess(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(
		w,
		callbackPageTemplate,
		"Hihuu — Signed in",
		"#16a34a", "rgba(22, 163, 74, 0.10)",
		"#4ade80", "rgba(74, 222, 128, 0.12)",
		checkIconSVG,
		"You're signed in",
		"You can close this tab and return to your terminal.",
		"",
	)
}

func writeCallbackError(w http.ResponseWriter, status int, title, message, detail string) {
	detailHTML := ""
	if detail != "" {
		detailHTML = fmt.Sprintf(`<div class="detail">%s</div>`, html.EscapeString(detail))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(
		w,
		callbackPageTemplate,
		"Hihuu — "+html.EscapeString(title),
		"#dc2626", "rgba(220, 38, 38, 0.10)",
		"#f87171", "rgba(248, 113, 113, 0.12)",
		errorIconSVG,
		html.EscapeString(title),
		html.EscapeString(message),
		detailHTML,
	)
}
