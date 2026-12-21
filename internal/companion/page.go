package companion

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var pageText = map[string]map[string]string{
	"en": {
		"title": "boxify – boxes", "never": "never reported", "seen": "last report", "ago": "ago",
		"agent": "Agent", "image": "Image", "wlan": "WLAN", "spotify": "Spotify", "temp": "Temperature",
		"uptime": "Running for", "playing": "Playing", "cards": "Cards", "backups": "Backups",
		"nobackup": "no backup yet", "errors": "Recent warnings", "ok": "all fine", "yes": "logged in", "no": "not logged in",
		"p.spotify":          "Spotify login missing – open the box's web page and pair again",
		"p.undervoltage_now": "Undervoltage right now – power supply or cable too weak",
		"p.undervoltage":     "Undervoltage since start – power supply or cable too weak",
		"p.hot":              "Very warm", "p.errors": "Errors in the last 24 h (see below)",
		"hint":   "Boxes report every 5 minutes while switched on. A box that is off simply does not report.",
		"notify": "Notifications", "notifyOn": "Problems are sent to the webhook.", "notifyOff": "Off (set BOXIFY_WEBHOOK_URL).",
		"notifyTest": "Send test message", "testOK": "Test message sent.", "testErr": "Test message failed: ",
		"waiting": "Box waiting to be added", "waitingKnown": "set up again?", "code": "Code", "from": "from",
		"waitHelp": "Check that the web page of the box (More → Server) shows the same code.",
		"name":     "Name", "addNew": "as a new box", "replaces": "replaces %s (restore)", "add": "Add", "reject": "Reject",
		"restoreHelp":      "Restoring gives this box the name, cards, settings and (if kept here) the Spotify login of the old one; the old one stops reporting.",
		"p.shared_account": "Another box uses the same Spotify account – only one of them can play at a time",
		"spotifyKept":      "Spotify login kept here (for restoring)",
		"manage":           "Manage", "serial": "Serial number", "remove": "Remove box", "removeConfirm": "yes, remove",
		"removeHelp": "The box stops reporting to this server. Backups stay here, a kept Spotify login is deleted.",
		"m.added":    "Box added. It connects within a few seconds.", "m.rejected": "Request rejected.",
		"m.exists": "A box with this name exists – choose another name or “replaces”.", "m.badname": "Name: letters, digits and - only (max. 63).",
		"m.gone": "This request is no longer there (expired or the box asked again).", "m.removed": "Box removed.",
		"m.confirm": "Tick the box to confirm.", "m.error": "That did not work, see the server log.",
		"m.saved": "Saved.", "m.restored": "Card restored – every box of the group gets it within a minute.",
		"groups": "Sync groups", "groupsHelp": "Boxes of a group with sync on share their cards: a card taught on one box plays on all of them, a deleted card disappears everywhere (within a minute). Volume and other settings stay per box.",
		"syncOn": "Keep cards in sync", "syncIsOn": "in sync", "syncIsOff": "not in sync", "members": "Boxes", "libCards": "Cards in the group",
		"conflicts": "Different cards with the same ID – which one is right?", "takeTheirs": "take the one from %s", "keepGroup": "keep", "conflictLine": "%s: group has “%s”, %s has “%s”",
		"trash": "Trash (30 days)", "deletedBy": "deleted on %s", "restoreCard": "restore", "group": "Group", "newGroup": "or new group", "move": "Move", "save": "Save", "spotifyBackup": "Spotify login on the server", "spotifyBackupYes": "kept, last update", "spotifyBackupNo": "not kept (switch on in the box: More → Server)", "rename": "Rename", "nameNew": "Name (for a new box; “replaces” keeps the old name)",
		"none2": "No boxes yet. A box with this server's address (More → Server in its web page) shows up here to be added.",
	},
	"de": {
		"title": "boxify – Boxen", "never": "hat sich noch nie gemeldet", "seen": "zuletzt gemeldet", "ago": "",
		"agent": "Agent", "image": "Image", "wlan": "WLAN", "spotify": "Spotify", "temp": "Temperatur",
		"uptime": "Läuft seit", "playing": "Spielt", "cards": "Karten", "backups": "Sicherungen",
		"nobackup": "noch keine Sicherung", "errors": "Letzte Warnungen", "ok": "alles in Ordnung", "yes": "angemeldet", "no": "nicht angemeldet",
		"p.spotify":          "Spotify-Anmeldung fehlt – Weboberfläche der Box öffnen und neu koppeln",
		"p.undervoltage_now": "Gerade Unterspannung – Netzteil oder Kabel zu schwach",
		"p.undervoltage":     "Unterspannung seit dem Start – Netzteil oder Kabel zu schwach",
		"p.hot":              "Sehr warm", "p.errors": "Fehler in den letzten 24 h (siehe unten)",
		"hint":   "Eingeschaltete Boxen melden sich alle 5 Minuten. Eine ausgeschaltete Box meldet sich einfach nicht.",
		"notify": "Benachrichtigungen", "notifyOn": "Probleme werden an den Webhook geschickt.", "notifyOff": "Aus (BOXIFY_WEBHOOK_URL setzen).",
		"notifyTest": "Testmeldung senden", "testOK": "Testmeldung verschickt.", "testErr": "Testmeldung fehlgeschlagen: ",
		"waiting": "Box möchte sich verbinden", "waitingKnown": "neu aufgesetzt?", "code": "Code", "from": "von",
		"waitHelp": "Prüfen, ob die Weboberfläche der Box (Mehr → Server) denselben Code zeigt.",
		"name":     "Name", "addNew": "als neue Box", "replaces": "ersetzt %s (wiederherstellen)", "add": "Aufnehmen", "reject": "Ablehnen",
		"restoreHelp":      "Wiederherstellen gibt dieser Box Namen, Karten, Einstellungen und (falls hier gesichert) die Spotify-Anmeldung der alten; die alte meldet sich nicht mehr.",
		"p.shared_account": "Eine andere Box nutzt dasselbe Spotify-Konto – es kann immer nur eine spielen",
		"spotifyKept":      "Spotify-Anmeldung hier gesichert (für die Wiederherstellung)",
		"manage":           "Verwalten", "serial": "Seriennummer", "remove": "Box entfernen", "removeConfirm": "ja, entfernen",
		"removeHelp": "Die Box meldet sich nicht mehr bei diesem Server. Die Sicherungen bleiben hier, eine gesicherte Spotify-Anmeldung wird gelöscht.",
		"m.added":    "Box aufgenommen. Sie verbindet sich in wenigen Sekunden.", "m.rejected": "Anfrage abgelehnt.",
		"m.exists": "Diesen Namen gibt es schon – anderen Namen wählen oder „ersetzt“.", "m.badname": "Name: nur Buchstaben, Ziffern und - (max. 63).",
		"m.gone": "Diese Anfrage gibt es nicht mehr (abgelaufen oder die Box hat neu gefragt).", "m.removed": "Box entfernt.",
		"m.confirm": "Zum Bestätigen das Häkchen setzen.", "m.error": "Das hat nicht geklappt, siehe Server-Log.",
		"m.saved": "Gespeichert.", "m.restored": "Karte wiederhergestellt – alle Boxen der Gruppe bekommen sie innerhalb einer Minute.",
		"groups": "Sync-Gruppen", "groupsHelp": "Boxen einer Gruppe mit Abgleich teilen ihre Karten: Eine auf einer Box angelernte Karte spielt auf allen, eine gelöschte verschwindet überall (innerhalb einer Minute). Lautstärke und andere Einstellungen bleiben je Box.",
		"syncOn": "Karten abgleichen", "syncIsOn": "abgeglichen", "syncIsOff": "nicht abgeglichen", "members": "Boxen", "libCards": "Karten in der Gruppe",
		"conflicts": "Unterschiedliche Karten mit derselben Nummer – welche stimmt?", "takeTheirs": "die von %s nehmen", "keepGroup": "behalten", "conflictLine": "%s: Gruppe hat „%s“, %s hat „%s“",
		"trash": "Papierkorb (30 Tage)", "deletedBy": "gelöscht auf %s", "restoreCard": "wiederherstellen", "group": "Gruppe", "newGroup": "oder neue Gruppe", "move": "Verschieben", "save": "Speichern", "spotifyBackup": "Spotify-Anmeldung auf dem Server", "spotifyBackupYes": "gesichert, zuletzt aktualisiert", "spotifyBackupNo": "nicht gesichert (auf der Box einschalten: Mehr → Server)", "rename": "Umbenennen", "nameNew": "Name (für eine neue Box; „ersetzt“ behält den alten Namen)",
		"none2": "Noch keine Boxen. Eine Box mit der Adresse dieses Servers (Mehr → Server in ihrer Weboberfläche) erscheint hier zum Aufnehmen.",
	},
}

func lang(r *http.Request) string {
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		l := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		if strings.HasPrefix(l, "de") {
			return "de"
		}
		if strings.HasPrefix(l, "en") {
			return "en"
		}
	}
	return "en"
}

func since(d time.Duration, l string) string {
	var s string
	switch {
	case d < time.Minute:
		s = fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		s = fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		s = fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
	default:
		s = fmt.Sprintf("%d d", int(d.Hours()/24))
	}
	if l == "de" {
		return "vor " + s
	}
	return s + " ago"
}

var pageTmpl = template.Must(template.New("page").Funcs(template.FuncMap{
	"backupTime": func(f string) string {
		t, err := time.Parse("20060102T150405Z", strings.TrimSuffix(f, ".json"))
		if err != nil {
			return f
		}
		return t.Local().Format("02.01.2006 15:04")
	},
	"clock": func(t time.Time) string { return t.Local().Format("02.01. 15:04") },
	"tf":    func(string, ...any) string { return "" },
	// replaced per request (language, current time)
	"t":      func(string) string { return "" },
	"ago":    func(time.Time) string { return "" },
	"uptime": func(int64) string { return "" },
}).Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
{{if not .Pending}}<meta http-equiv="refresh" content="60;url=/">{{end}}<title>{{t "title"}}</title>
<style>
body{font-family:system-ui,sans-serif;margin:0;padding:16px;background:#f6f4ef;color:#222;max-width:900px;margin:auto}
h1{font-size:1.4em} .box{background:#fff;border-radius:14px;padding:14px 16px;margin:12px 0;box-shadow:0 1px 3px #0002}
.box h2{margin:0 0 6px;font-size:1.2em;display:flex;gap:8px;align-items:center}
.dot{width:12px;height:12px;border-radius:50%;background:#bbb;display:inline-block}.dot.ok{background:#3a3}.dot.warn{background:#e90}.dot.off{background:#bbb}
dl{display:grid;grid-template-columns:max-content 1fr;gap:2px 12px;margin:8px 0}dt{color:#666}dd{margin:0}
.wait{border:2px solid #e90}.code{font-size:1.6em;font-weight:700;letter-spacing:.15em}
form.row{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:8px 0} input,select,button{font:inherit;padding:6px 10px}
.msg{background:#dceefc;border-radius:8px;padding:8px 12px}
.prob{background:#fff3d6;border-radius:8px;padding:6px 10px;margin:4px 0}.muted{color:#777;font-size:.9em}
ul{margin:4px 0;padding-left:18px} details{margin-top:6px} a{color:#1a5fb4}
@media (prefers-color-scheme:dark){body{background:#1d1d1d;color:#eee}.box{background:#2a2a2a}.msg{background:#1c3a52}.prob{background:#4a3a10}dt,.muted{color:#aaa}a{color:#8ab4f8}}
</style></head><body>
<h1>{{t "title"}}</h1>
<p class="muted">{{t "hint"}}</p>
{{if .Msg}}<p class="msg">{{t (printf "m.%s" .Msg)}}</p>{{end}}
{{$boxes := .Boxes}}{{range .Pending}}<div class="box wait">
<h2>{{if .KnownAs}}{{.KnownAs}} – {{t "waitingKnown"}}{{else}}{{t "waiting"}}{{end}}</h2>
<p>{{t "code"}} <span class="code">{{.Code}}</span></p>
<p class="muted">{{.Hostname}} · {{t "from"}} {{.Remote}} · {{.AgentVersion}} · {{ago .Created}}</p>
<p class="muted">{{t "waitHelp"}}</p>
<form class="row" method="post" action="/pair/{{.ID}}/approve">
<label>{{t "nameNew"}} <input name="name" value="{{if .KnownAs}}{{.KnownAs}}{{else}}{{.Hostname}}{{end}}" maxlength="63" pattern="[A-Za-z0-9][A-Za-z0-9\-]{0,62}"></label>
<select name="replace"><option value="">{{t "addNew"}}</option>{{$known := .KnownAs}}{{range $boxes}}<option value="{{.Name}}"{{if eq .Name $known}} selected{{end}}>{{tf "replaces" .Name}}</option>{{end}}</select>
<button type="submit">{{t "add"}}</button></form>
<p class="muted">{{t "restoreHelp"}}</p>
<form method="post" action="/pair/{{.ID}}/reject"><button type="submit">{{t "reject"}}</button></form>
</div>{{end}}
{{if and (not .Boxes) (not .Pending)}}<p>{{t "none2"}}</p>{{end}}
{{range .Boxes}}<div class="box">
<h2><span class="dot {{if not .Seen}}off{{else if .Problems}}warn{{else}}ok{{end}}"></span>{{.Name}}</h2>
{{if not .Seen}}<p class="muted">{{t "never"}}</p>{{else}}
<p class="muted">{{t "seen"}}: {{ago .Record.Received}} ({{clock .Record.Received}})</p>
{{range .Problems}}<div class="prob">{{t (printf "p.%s" .)}}</div>{{else}}<div class="muted">✓ {{t "ok"}}</div>{{end}}
<dl>
<dt>{{t "spotify"}}</dt><dd>{{if .Record.SpotifyLoggedIn}}{{t "yes"}}{{if .Record.SpotifyUser}} ({{.Record.SpotifyUser}}){{end}}{{else}}{{t "no"}}{{end}}</dd>
<dt>{{t "spotifyBackup"}}</dt><dd>{{if .Spotify}}✓ {{t "spotifyBackupYes"}} ({{clock .SpotifyAt}}){{else}}{{t "spotifyBackupNo"}}{{end}}</dd>
{{if .Record.Playing}}<dt>{{t "playing"}}</dt><dd>{{.Record.Track}}</dd>{{end}}
<dt>{{t "cards"}}</dt><dd>{{.Record.Cards}}</dd>
<dt>{{t "group"}}</dt><dd>{{.Group}}</dd>
{{if .Record.WLAN}}<dt>{{t "wlan"}}</dt><dd>{{.Record.WLAN}}</dd>{{end}}
{{if .Record.TempC}}<dt>{{t "temp"}}</dt><dd>{{printf "%.0f" .Record.TempC}} °C</dd>{{end}}
<dt>{{t "uptime"}}</dt><dd>{{uptime .Record.UptimeSeconds}}</dd>
<dt>{{t "agent"}}</dt><dd>{{.Record.AgentVersion}}</dd>
{{if .Record.ImageVersion}}<dt>{{t "image"}}</dt><dd>{{.Record.ImageVersion}}</dd>{{end}}
</dl>
{{if .Record.Errors}}<details><summary>{{t "errors"}} ({{len .Record.Errors}})</summary><ul>{{range .Record.Errors}}<li class="muted">{{clock .Time}} {{.Level}} {{.Msg}}</li>{{end}}</ul></details>{{end}}
{{end}}
{{$name := .Name}}<details><summary>{{t "backups"}} ({{len .Backups}})</summary>
{{if .Backups}}<ul>{{range .Backups}}<li><a href="/boxes/{{$name}}/backups/{{.}}">{{backupTime .}}</a></li>{{end}}</ul>{{else}}<p class="muted">{{t "nobackup"}}</p>{{end}}</details>
<details><summary>{{t "manage"}}</summary>
{{if .Serial}}<p class="muted">{{t "serial"}}: {{.Serial}}</p>{{end}}
<form class="row" method="post" action="/boxes/{{$name}}/remove"><label><input type="checkbox" name="confirm" value="yes" required> {{t "removeConfirm"}}</label><button type="submit">{{t "remove"}}</button></form>
<p class="muted">{{t "removeHelp"}}</p>
<form class="row" method="post" action="/boxes/{{$name}}/rename"><label>{{t "name"}} <input name="name" value="{{$name}}" maxlength="63" size="14" pattern="[A-Za-z0-9][A-Za-z0-9\-]{0,62}"></label><button type="submit">{{t "rename"}}</button></form>
<form class="row" method="post" action="/boxes/{{$name}}/group"><label>{{t "group"}} <select name="group">{{$cur := .Group}}{{range $.Groups}}<option{{if eq .Name $cur}} selected{{end}}>{{.Name}}</option>{{end}}</select></label>
<label>{{t "newGroup"}} <input name="new" maxlength="63" size="12" pattern="[A-Za-z0-9][A-Za-z0-9\-]{0,62}"></label><button type="submit">{{t "move"}}</button></form></details>
</div>{{end}}
<div class="box"><h2>{{t "groups"}}</h2><p class="muted">{{t "groupsHelp"}}</p>
{{range .Groups}}{{$g := .Name}}<h3>{{.Name}} – {{if .Sync}}{{t "syncIsOn"}}{{else}}{{t "syncIsOff"}}{{end}}</h3>
<p class="muted">{{t "members"}}: {{range $i, $b := .Boxes}}{{if $i}}, {{end}}{{$b}}{{else}}–{{end}}{{if .Sync}} · {{t "libCards"}}: {{.Cards}}{{end}}</p>
<form class="row" method="post" action="/groups/{{.Name}}/sync"><label><input type="checkbox" name="sync" value="on"{{if .Sync}} checked{{end}}> {{t "syncOn"}}</label><button type="submit">{{t "save"}}</button></form>
{{if .Conflicts}}<div class="prob"><p>{{t "conflicts"}}</p>{{range .Conflicts}}
<form class="row" method="post" action="/groups/{{$g}}/conflict"><input type="hidden" name="id" value="{{.ID}}"><input type="hidden" name="box" value="{{.Box}}">
<span>{{tf "conflictLine" .ID .Group .Box .Theirs}}</span>
<button type="submit" name="take" value="theirs">{{tf "takeTheirs" .Box}}</button><button type="submit" name="take" value="ours">{{t "keepGroup"}}</button></form>{{end}}</div>{{end}}
{{if .Trash}}<details><summary>{{t "trash"}} ({{len .Trash}})</summary><ul>{{range .Trash}}
<li><form class="row" method="post" action="/groups/{{$g}}/restore"><input type="hidden" name="id" value="{{.ID}}"><span>{{.Title}} <span class="muted">({{clock .Time}}, {{tf "deletedBy" .By}})</span></span><button type="submit">{{t "restoreCard"}}</button></form></li>{{end}}</ul></details>{{end}}
{{end}}</div>
<div class="box"><h2>{{t "notify"}}</h2>
{{if .Test}}<div class="prob">{{if eq .Test "ok"}}{{t "testOK"}}{{else}}{{t "testErr"}}{{.Test}}{{end}}</div>{{end}}
{{if .Notify}}<p class="muted">{{t "notifyOn"}}</p><form method="post" action="/notify-test"><button type="submit">{{t "notifyTest"}}</button></form>
{{else}}<p class="muted">{{t "notifyOff"}}</p>{{end}}</div>
</body></html>`))

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	l := lang(r)
	now := s.now()
	tm, err := pageTmpl.Clone()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tm.Funcs(template.FuncMap{
		"t":   func(k string) string { return pageText[l][k] },
		"tf":  func(k string, a ...any) string { return fmt.Sprintf(pageText[l][k], a...) },
		"ago": func(t time.Time) string { return since(now.Sub(t), l) },
		"uptime": func(sec int64) string {
			return strings.TrimSuffix(strings.TrimPrefix(since(time.Duration(sec)*time.Second, l), "vor "), " ago")
		},
	})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	test := r.URL.Query().Get("test")
	if len(test) > 200 {
		test = test[:200]
	}
	msg := r.URL.Query().Get("msg")
	if _, ok := pageText[l]["m."+msg]; !ok {
		msg = ""
	}
	data := map[string]any{"Lang": l, "Boxes": s.boxes(), "Pending": s.pendingViews(), "Msg": msg, "Groups": s.groupViews(),
		"Notify": s.Notify != nil && s.Notify.URL != "", "Test": test}
	if err := tm.Execute(w, data); err != nil {
		s.log().Error("status page", "err", err)
	}
}

func (s *Server) notifyTest(w http.ResponseWriter, r *http.Request) {
	res := "ok"
	if err := s.Notify.Test(r.Context()); err != nil {
		res = err.Error()
	}
	http.Redirect(w, r, "/?test="+url.QueryEscape(res), http.StatusSeeOther)
}
