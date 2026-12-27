package mail

import "html/template"

type layoutData struct {
	Content
	Brand                     Brand
	Site, Lang                string
	Words                     words
	OutlookOpen, OutlookClose template.HTML
}

// Outlook on Windows ignores max-width, so it alone gets a table of the
// column's width. The template would drop the comments, so they come as data.
const (
	outlookOpen  template.HTML = `<!--[if mso]><table role="presentation" width="560" align="center" cellpadding="0" cellspacing="0" border="0"><tr><td><![endif]-->`
	outlookClose template.HTML = `<!--[if mso]></td></tr></table><![endif]-->`
)

// layoutHTML is written for mail apps: tables for structure, the light
// colours inline, and the dark ones in the one style block, by class, since
// some apps drop that block. Outlook on Windows hands no fonts down to a table
// inside a table, so each cell with words names them. No script, web font or tracking picture.
var layoutHTML = template.Must(template.New("mail").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="supported-color-schemes" content="light dark">
<title>{{.Subject}}</title>
<style>
:root { color-scheme: light dark; supported-color-schemes: light dark; }
{{with .Brand.Dark}}@media (prefers-color-scheme: dark) {
.m-page { background-color: {{.Page}} !important; }
.m-card { background-color: {{.Card}} !important; border-color: {{.Border}} !important; }
.m-quiet { background-color: {{.Quiet}} !important; }
.m-text { color: {{.Text}} !important; }
.m-muted { color: {{.Muted}} !important; }
.m-link { color: {{.Primary}} !important; }
.m-button { background-color: {{.Primary}} !important; }
.m-label { color: {{.OnPrimary}} !important; }
.m-edge { border-left-color: {{.Border}} !important; }
.m-edge-bad { border-left-color: {{.Bad}} !important; }
.m-edge-warning { border-left-color: {{.Warning}} !important; }
}{{end}}
</style>
</head>
{{- $c := .Brand.Light}}{{$fonts := .Words.Fonts}}
<body class="m-page" style="margin:0;padding:0;background-color:{{$c.Page}};">
{{- with .Text}}
<div style="display:none;max-height:0;overflow:hidden;mso-hide:all;">{{index . 0}}</div>
{{- end}}
<table role="presentation" class="m-page" width="100%" cellpadding="0" cellspacing="0" border="0" bgcolor="{{$c.Page}}" style="background-color:{{$c.Page}};">
<tr><td align="center" style="padding:24px 12px;">
{{.OutlookOpen}}
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:560px;margin:0 auto;table-layout:fixed;text-align:left;">
<tr><td style="padding:0 4px 16px;">
<table role="presentation" cellpadding="0" cellspacing="0" border="0">
<tr>
{{- with .Brand.LogoURL}}
<td width="46" valign="middle" style="width:46px;"><img src="{{.}}" width="36" height="36" alt="" style="display:block;width:36px;height:36px;border:0;border-radius:8px;"></td>
{{- end}}
<td class="m-text" valign="middle" style="font-family:{{$fonts}};font-size:18px;line-height:1.3;font-weight:600;color:{{$c.Text}};overflow-wrap:anywhere;">{{.Brand.Name}}</td>
</tr>
</table>
</td></tr>
<tr><td class="m-card" bgcolor="{{$c.Card}}" style="padding:28px 24px 24px;background-color:{{$c.Card}};border:1px solid {{$c.Border}};border-radius:12px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="table-layout:fixed;">
<tr><td class="m-text" style="font-family:{{$fonts}};color:{{$c.Text}};overflow-wrap:anywhere;word-break:break-word;">
<h1 style="margin:0;font-size:22px;line-height:1.3;font-weight:700;">{{.Subject}}</h1>
</td></tr>
{{- range $i, $text := .Text}}
<tr><td class="m-text" style="font-family:{{$fonts}};padding-top:{{if $i}}20px{{else}}12px{{end}};font-size:16px;line-height:1.55;color:{{$c.Text}};overflow-wrap:anywhere;word-break:break-word;">{{$text}}</td></tr>
{{- end}}
{{- range $i, $row := .Rows}}
<tr><td style="padding-top:{{if $i}}12px{{else}}16px{{end}};">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="table-layout:fixed;">
<tr><td class="m-quiet m-edge{{with .Level}}-{{.}}{{end}}" bgcolor="{{$c.Quiet}}" style="font-family:{{$fonts}};padding:14px 16px;background-color:{{$c.Quiet}};border-left:4px solid {{if eq .Level "bad"}}{{$c.Bad}}{{else if eq .Level "warning"}}{{$c.Warning}}{{else}}{{$c.Border}}{{end}};border-radius:6px;font-size:15px;line-height:1.5;overflow-wrap:anywhere;word-break:break-word;">
{{- with .Title}}
<div class="m-text" style="font-weight:700;color:{{$c.Text}};">{{.}}</div>
{{- end}}
{{- with .Text}}
<div class="m-muted" style="color:{{$c.Muted}};">{{.}}</div>
{{- end}}
{{- if .Link.URL}}
<div style="padding-top:6px;"><a class="m-link" href="{{.Link.URL}}" style="font-weight:600;color:{{$c.Primary}};text-decoration:underline;">{{.Link.Label}}</a></div>
{{- end}}
</td></tr>
</table>
</td></tr>
{{- end}}
{{- if .Button.URL}}
<tr><td style="padding-top:20px;">
<table role="presentation" cellpadding="0" cellspacing="0" border="0">
<tr><td class="m-button" align="center" bgcolor="{{$c.Primary}}" style="font-family:{{$fonts}};background-color:{{$c.Primary}};border-radius:8px;overflow-wrap:anywhere;word-break:break-word;mso-padding-alt:13px 22px;">
<a class="m-label" href="{{.Button.URL}}" style="display:inline-block;padding:13px 22px;font-size:16px;line-height:1.25;font-weight:600;color:{{$c.OnPrimary}};text-decoration:none;border-radius:8px;">{{.Button.Label}}</a>
</td></tr>
</table>
</td></tr>
{{- end}}
{{- with .Quiet}}
<tr><td style="padding-top:20px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="table-layout:fixed;">
<tr><td class="m-quiet m-muted" bgcolor="{{$c.Quiet}}" style="font-family:{{$fonts}};padding:12px 16px;background-color:{{$c.Quiet}};border-radius:8px;font-size:14px;line-height:1.5;color:{{$c.Muted}};overflow-wrap:anywhere;word-break:break-word;">{{.}}</td></tr>
</table>
</td></tr>
{{- end}}
{{- if .Button.URL}}
<tr><td class="m-muted" style="font-family:{{$fonts}};padding-top:20px;font-size:13px;line-height:1.5;color:{{$c.Muted}};">{{.Words.NotWorking}}<br><a class="m-link" href="{{.Button.URL}}" style="color:{{$c.Primary}};text-decoration:underline;word-break:break-all;">{{.Button.URL}}</a></td></tr>
{{- end}}
{{- if or .Reason .OptOut.URL}}
<tr><td class="m-muted" style="font-family:{{$fonts}};padding-top:12px;font-size:13px;line-height:1.5;color:{{$c.Muted}};overflow-wrap:anywhere;word-break:break-word;">{{.Reason}}
{{- if .OptOut.URL}} <a class="m-link" href="{{.OptOut.URL}}" style="color:{{$c.Primary}};text-decoration:underline;">{{.OptOut.Label}}</a>{{end}}</td></tr>
{{- end}}
</table>
</td></tr>
<tr><td class="m-muted" style="font-family:{{$fonts}};padding:16px 4px 0;font-size:13px;line-height:1.6;color:{{$c.Muted}};overflow-wrap:anywhere;word-break:break-word;">{{.Words.Sent}}
{{- if or .Site .Brand.Support}}<br>
{{- with .Site}}<a class="m-link" href="{{$.Brand.SiteURL}}" style="color:{{$c.Primary}};text-decoration:underline;">{{.}}</a>{{end}}
{{- if and .Site .Brand.Support}} &nbsp;&middot;&nbsp; {{end}}
{{- with .Brand.Support}}<a class="m-link" href="mailto:{{.}}" style="color:{{$c.Primary}};text-decoration:underline;">{{.}}</a>{{end}}
{{- end}}</td></tr>
</table>
{{.OutlookClose}}
</td></tr>
</table>
</body>
</html>
`))
