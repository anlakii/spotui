package spotify

import (
	"html/template"
	"net/http"
)

var loginPageTmpl = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>spotui — {{if .OK}}logged in{{else}}login failed{{end}}</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100vh; display: grid; place-items: center;
    background: radial-gradient(circle at 30% 20%, #1f2a24 0%, #121212 55%);
    color: #e8e8e8;
    font: 16px/1.5 -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
  }
  .card {
    width: min(440px, 92vw); padding: 36px 32px; border-radius: 16px;
    background: #181818; border: 1px solid #2a2a2a; text-align: center;
    box-shadow: 0 20px 60px rgba(0,0,0,.45);
  }
  .badge {
    width: 64px; height: 64px; margin: 0 auto 18px; border-radius: 50%;
    display: grid; place-items: center; font-size: 32px; font-weight: 700;
    color: #121212; background: {{if .OK}}#1ed760{{else}}#f15e6c{{end}};
  }
  h1 { margin: 0 0 8px; font-size: 22px; font-weight: 700; }
  p { margin: 0; color: #a7a7a7; }
  .detail { margin-top: 16px; padding: 10px 12px; border-radius: 8px;
    background: #242424; color: #f3a0a8; font: 13px/1.4 ui-monospace, Menlo, Consolas, monospace;
    text-align: left; word-break: break-word; }
  .brand { margin-top: 24px; font-size: 12px; letter-spacing: .12em; text-transform: uppercase; color: #6a6a6a; }
</style>
</head>
<body>
  <main class="card">
    <div class="badge">{{if .OK}}&#10003;{{else}}!{{end}}</div>
    {{if .OK}}
    <h1>You're logged in</h1>
    <p>spotui is connected to your Spotify account.<br>You can close this tab and return to your terminal.</p>
    {{else}}
    <h1>Login failed</h1>
    <p>Return to your terminal and try again.</p>
    {{if .Detail}}<div class="detail">{{.Detail}}</div>{{end}}
    {{end}}
    <div class="brand">spotui</div>
  </main>
</body>
</html>
`))

func writeLoginPage(w http.ResponseWriter, status int, ok bool, detail string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	_ = loginPageTmpl.Execute(w, struct {
		OK     bool
		Detail string
	}{ok, detail})
}
