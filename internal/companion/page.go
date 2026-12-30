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
		"hint":   "Boxes report every minute while switched on. A box that is off simply does not report.",
		"notify": "Notifications", "notifyOn": "Problems are sent to the webhook.", "notifyOff": "Off (set BOXIFY_WEBHOOK_URL).",
		"notifyTest": "Send test message", "testOK": "Test message sent.", "testErr": "Test message failed: ",
		"waiting": "Box waiting to be added", "waitingKnown": "set up again?", "code": "Code", "from": "from",
		"waitHelp": "Check that the web page of the box (System → Server) shows the same code.",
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
		"trash": "Trash (30 days)", "deletedBy": "deleted on %s", "restoreCard": "restore", "group": "Group", "newGroup": "or new group", "move": "Move", "save": "Save", "spotifyBackup": "Spotify login on the server", "spotifyBackupYes": "kept, last update", "spotifyBackupNo": "not kept (switch on in the box: System → Server)", "rename": "Rename", "nameNew": "Name (for a new box; “replaces” keeps the old name)",
		"server": "Server", "sProblems": "boxes to check", "sProblem": "box to check", "sWaitingN": "waiting to be added", "sConflictsN": "conflicts", "secWaiting": "Waiting to be added", "secBoxes": "Boxes",
		"on": "online", "off": "off", "sWarn": "check", "sNever": "new", "notifyWebhook": "Webhook", "notifyActive": "active", "notifyInactive": "off",
		"tabBoxes": "Boxes", "tabGroups": "Groups", "tabNotify": "Notifications", "offHint": "Switched off or not reachable – the values are from the last report.", "spotifyBackupShort": "Spotify backup", "spotifyBackupNoShort": "not kept (box: System → Server)",
		"none2": "No boxes yet. A box with this server's address (System → Server in its web page) shows up here to be added.",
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
		"hint":   "Eingeschaltete Boxen melden sich jede Minute. Eine ausgeschaltete Box meldet sich einfach nicht.",
		"notify": "Benachrichtigungen", "notifyOn": "Probleme werden an den Webhook geschickt.", "notifyOff": "Aus (BOXIFY_WEBHOOK_URL setzen).",
		"notifyTest": "Testmeldung senden", "testOK": "Testmeldung verschickt.", "testErr": "Testmeldung fehlgeschlagen: ",
		"waiting": "Box möchte sich verbinden", "waitingKnown": "neu aufgesetzt?", "code": "Code", "from": "von",
		"waitHelp": "Prüfen, ob die Weboberfläche der Box (System → Server) denselben Code zeigt.",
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
		"groups": "Sync-Gruppen", "groupsHelp": "Boxen einer synchronisierten Gruppe teilen ihre Karten: Eine auf einer Box angelernte Karte spielt auf allen, eine gelöschte verschwindet überall (innerhalb einer Minute). Lautstärke und andere Einstellungen bleiben je Box.",
		"syncOn": "Karten synchronisieren", "syncIsOn": "synchronisiert", "syncIsOff": "nicht synchronisiert", "members": "Boxen", "libCards": "Karten in der Gruppe",
		"conflicts": "Unterschiedliche Karten mit derselben Nummer – welche stimmt?", "takeTheirs": "die von %s nehmen", "keepGroup": "behalten", "conflictLine": "%s: Gruppe hat „%s“, %s hat „%s“",
		"trash": "Papierkorb (30 Tage)", "deletedBy": "gelöscht auf %s", "restoreCard": "wiederherstellen", "group": "Gruppe", "newGroup": "oder neue Gruppe", "move": "Verschieben", "save": "Speichern", "spotifyBackup": "Spotify-Anmeldung auf dem Server", "spotifyBackupYes": "gesichert, zuletzt aktualisiert", "spotifyBackupNo": "nicht gesichert (auf der Box einschalten: System → Server)", "rename": "Umbenennen", "nameNew": "Name (für eine neue Box; „ersetzt“ behält den alten Namen)",
		"server": "Server", "sProblems": "Boxen prüfen", "sProblem": "Box prüfen", "sWaitingN": "warten auf Aufnahme", "sConflictsN": "Konflikte", "secWaiting": "Wartet auf Aufnahme", "secBoxes": "Boxen",
		"on": "online", "off": "aus", "sWarn": "prüfen", "sNever": "neu", "notifyWebhook": "Webhook", "notifyActive": "aktiv", "notifyInactive": "aus",
		"tabBoxes": "Boxen", "tabGroups": "Gruppen", "tabNotify": "Benachrichtigungen", "offHint": "Ausgeschaltet oder nicht erreichbar – die Werte sind von der letzten Meldung.", "spotifyBackupShort": "Spotify-Sicherung", "spotifyBackupNoShort": "aus (Box: System → Server)",
		"none2": "Noch keine Boxen. Eine Box mit der Adresse dieses Servers (System → Server in ihrer Weboberfläche) erscheint hier zum Aufnehmen.",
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
	"online": func(time.Time) bool { return false },
}).Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
{{if not .Pending}}<meta http-equiv="refresh" content="60;url=/?tab={{.Tab}}">{{end}}<title>{{t "title"}}</title>
<style>
:root{--bg:#f4f2ec;--card:#fff;--line:#e6e2d8;--text:#1f2a27;--muted:#6b746f;--brand:#2f5d50;--brand2:#f2b84b;--ok:#2e9a5a;--warn:#d98a00;--off:#a3a8a5;--warnbg:#fff4dc;--infobg:#e3eef9;--danger:#b3261e;--tile:#f7f6f2;--shadow:0 1px 2px #0000000d,0 4px 14px #0000000a}
@media (prefers-color-scheme:dark){:root{--bg:#151917;--card:#1f2523;--line:#2f3633;--text:#e8ecea;--muted:#9aa39f;--brand:#7fc3ac;--warnbg:#3b2f12;--infobg:#17324a;--danger:#ff8a80;--tile:#262d2a;--shadow:none}}
*{box-sizing:border-box}
body{margin:0;font:15px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif;background:var(--bg);color:var(--text)}
a{color:var(--brand)}
.wrap{max-width:1100px;margin:0 auto;padding:0 18px 40px}
header.top{background:#2f5d50;color:#fff}
nav.tabs{position:sticky;top:0;z-index:2;background:var(--bg);border-bottom:1px solid var(--line);margin-bottom:6px}
nav.tabs .wrap{display:flex;gap:4px;padding-top:8px;padding-bottom:8px}
nav.tabs a{flex:0 1 auto;display:inline-flex;align-items:center;justify-content:center;gap:8px;padding:9px 18px;border-radius:10px;color:var(--muted);text-decoration:none;font-weight:500}
nav.tabs a:hover{color:var(--text)}
nav.tabs a.active{background:var(--card);color:var(--text);font-weight:600;box-shadow:var(--shadow);border:1px solid var(--line)}
nav.tabs .badge{background:var(--brand2);color:#2b2100;border-radius:999px;font-size:.75em;font-weight:700;padding:0 7px;line-height:1.6}
@media (max-width:520px){nav.tabs .wrap{padding-left:8px;padding-right:8px}nav.tabs a{flex:1;padding:9px 6px;font-size:.92em}}
header.top .wrap{display:flex;flex-wrap:wrap;align-items:center;gap:14px 24px;padding-top:16px;padding-bottom:16px}
.logo{display:flex;align-items:center;gap:10px;font-size:1.35em;font-weight:700;letter-spacing:.01em}
.logo small{font-weight:400;opacity:.75;font-size:.7em;margin-left:2px}
.trouble{margin-left:auto;display:inline-flex;align-items:center;gap:8px;background:var(--brand2);color:#2b2100;border-radius:999px;padding:7px 14px;font-weight:700;text-decoration:none}
.trouble:hover{filter:brightness(1.05)}
.trouble svg{flex:none}
nav.tabs .count{background:var(--line);color:var(--muted);border-radius:999px;font-size:.75em;font-weight:700;padding:0 7px;line-height:1.6}
nav.tabs a.active .count{background:var(--tile);color:var(--text)}
h2.sec{font-size:.8em;text-transform:uppercase;letter-spacing:.08em;color:var(--muted);margin:28px 0 10px;font-weight:600}
.card{background:var(--card);border:1px solid var(--line);border-radius:14px;box-shadow:var(--shadow);padding:16px 18px}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,440px),1fr));gap:16px;align-items:start}
.head{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.head h3{margin:0;font-size:1.2em}
.when{margin-left:auto;color:var(--muted);font-size:.85em}
.pill{display:inline-flex;align-items:center;gap:6px;border-radius:999px;padding:2px 10px;font-size:.8em;font-weight:600;background:var(--tile);color:var(--muted)}
.pill.ok{background:#2e9a5a22;color:var(--ok)}.pill.warn{background:#d98a0022;color:var(--warn)}
.pill::before{content:"";width:8px;height:8px;border-radius:50%;background:currentColor}
.pill.plain::before{display:none}
.alert{background:var(--warnbg);border-radius:10px;padding:8px 12px;margin:10px 0 0;font-size:.92em}
.alert+.alert{margin-top:6px}
.info{background:var(--infobg);border-radius:10px;padding:10px 14px;margin:0 0 6px}
.tiles{display:grid;grid-template-columns:repeat(4,1fr);gap:8px;margin:14px 0 4px}
.tile{background:var(--tile);border-radius:10px;padding:8px 10px;min-width:0}
.tile span{display:block;font-size:.75em;color:var(--muted)}
.tile b{display:block;font-size:1.05em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.tile b.okc{color:var(--ok)}.tile b.warnc{color:var(--warn)}
.playing{margin:10px 0 0;padding:8px 12px;border-radius:10px;background:var(--tile);font-size:.92em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
dl.facts{display:grid;grid-template-columns:minmax(110px,35%) 1fr;gap:3px 14px;margin:12px 0 0;font-size:.9em}
dl.facts dt{color:var(--muted)}dl.facts dd{margin:0;min-width:0;overflow-wrap:anywhere}
.mono{font-family:ui-monospace,Menlo,monospace;font-size:.92em}
.muted{color:var(--muted);font-size:.88em}
details{border-top:1px solid var(--line);margin:12px -18px 0;padding:0 18px}
details+details{margin-top:0}
summary{cursor:pointer;padding:10px 0;font-weight:600;font-size:.92em;list-style:none;display:flex;align-items:center;gap:8px}
summary::-webkit-details-marker{display:none}
summary::before{content:"›";display:inline-block;width:10px;transition:transform .15s;color:var(--muted)}
details[open] summary::before{transform:rotate(90deg)}
summary .count{margin-left:auto;color:var(--muted);font-weight:400}
details>.body{padding:0 0 12px}
ul.list{list-style:none;margin:0;padding:0}ul.list li{padding:5px 0;border-bottom:1px dashed var(--line);font-size:.9em}ul.list li:last-child{border:0}
.sub{margin:10px 0 0;padding-top:10px;border-top:1px dashed var(--line)}
.sub:first-child{margin-top:0;padding-top:0;border:0}
.sub h4{margin:0 0 6px;font-size:.85em;color:var(--muted);font-weight:600}
form.row{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:6px 0}
label{display:inline-flex;align-items:center;gap:6px}
input,select,button{font:inherit;font-size:.92em;border-radius:8px;border:1px solid var(--line);background:var(--card);color:var(--text);padding:6px 10px}
input[type=checkbox]{width:16px;height:16px;accent-color:var(--brand)}
button{cursor:pointer;background:var(--tile);font-weight:600}
button:hover{border-color:var(--muted)}
button.primary{background:var(--brand);border-color:var(--brand);color:#fff}
@media (prefers-color-scheme:dark){button.primary{color:#0f1a16}}
button.danger{color:var(--danger);border-color:currentColor;background:transparent}
.wait{border:2px solid var(--brand2)}
.code{font:700 2em ui-monospace,Menlo,monospace;letter-spacing:.2em;background:var(--tile);border-radius:10px;padding:4px 14px;display:inline-block;margin:8px 0}
.chips{display:flex;flex-wrap:wrap;gap:6px;margin:8px 0}
.chip{background:var(--tile);border-radius:999px;padding:2px 10px;font-size:.85em}
.groups{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,440px),1fr));gap:16px}
.empty{text-align:center;padding:30px 18px;color:var(--muted)}
footer{color:var(--muted);font-size:.85em;margin-top:30px;text-align:center}
@media (max-width:520px){.tiles{grid-template-columns:repeat(2,1fr)}.trouble span{display:none}}
</style></head><body>
<header class="top"><div class="wrap">
<div class="logo"><svg width="34" height="34" viewBox="0 0 64 64" aria-hidden="true"><rect x="6" y="16" width="52" height="40" rx="9" fill="#e9f1ee"/><rect x="14" y="8" width="26" height="18" rx="3" fill="#f2b84b" transform="rotate(-8 27 17)"/><circle cx="24" cy="38" r="8" fill="#2f5d50"/><circle cx="24" cy="38" r="3" fill="#e9f1ee"/><rect x="38" y="32" width="12" height="4" rx="2" fill="#2f5d50"/><rect x="38" y="40" width="12" height="4" rx="2" fill="#2f5d50"/></svg>boxify <small>{{t "server"}}</small></div>
{{if .Troubled}}{{$pt := t "sProblems"}}{{if eq .Troubled 1}}{{$pt = t "sProblem"}}{{end}}<a class="trouble" href="/?tab=boxes#box-{{.FirstTrouble}}" title="{{.Troubled}} {{$pt}}" aria-label="{{.Troubled}} {{$pt}}"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3 2 20h20L12 3z"/><path d="M12 10v4"/><path d="M12 17h.01"/></svg><b>{{.Troubled}}</b><span>{{$pt}}</span></a>{{end}}
</div></div></header>
<nav class="tabs"><div class="wrap">
<a href="/?tab=boxes"{{if eq .Tab "boxes"}} class="active" aria-current="page"{{end}}>{{t "tabBoxes"}}<span class="count">{{len .Boxes}}</span>{{if .Pending}}<span class="badge" title="{{len .Pending}} {{t "sWaitingN"}}">+{{len .Pending}}</span>{{end}}</a>
<a href="/?tab=groups"{{if eq .Tab "groups"}} class="active" aria-current="page"{{end}}>{{t "tabGroups"}}<span class="count">{{len .Groups}}</span>{{if .Conflicts}}<span class="badge" title="{{.Conflicts}} {{t "sConflictsN"}}">{{.Conflicts}}</span>{{end}}</a>
<a href="/?tab=notify"{{if eq .Tab "notify"}} class="active" aria-current="page"{{end}}>{{t "tabNotify"}}</a>
</div></nav>
<main class="wrap">
{{if .Msg}}<div class="info">{{t (printf "m.%s" .Msg)}}</div>{{end}}
{{if .Test}}<div class="{{if eq .Test "ok"}}info{{else}}alert{{end}}">{{if eq .Test "ok"}}{{t "testOK"}}{{else}}{{t "testErr"}}{{.Test}}{{end}}</div>{{end}}

{{$boxes := .Boxes}}{{if .Pending}}<h2 class="sec">{{t "secWaiting"}}</h2><div class="grid">{{range .Pending}}<div class="card wait">
<div class="head"><h3>{{if .KnownAs}}{{.KnownAs}}{{else}}{{.Hostname}}{{end}}</h3><span class="pill warn">{{if .KnownAs}}{{t "waitingKnown"}}{{else}}{{t "waiting"}}{{end}}</span><span class="when">{{ago .Created}}</span></div>
<div class="code">{{.Code}}</div>
<p class="muted" style="margin:0 0 4px">{{t "waitHelp"}}</p>
<p class="muted" style="margin:0">{{.Hostname}} · {{t "from"}} {{.Remote}} · <span class="mono">{{.AgentVersion}}</span></p>
<div class="sub" style="margin-top:12px;padding-top:12px;border-top:1px dashed var(--line)">
<form method="post" action="/pair/{{.ID}}/approve">
<p style="margin:0 0 8px"><select name="replace" style="width:100%"><option value="">{{t "addNew"}}</option>{{$known := .KnownAs}}{{range $boxes}}<option value="{{.Name}}"{{if eq .Name $known}} selected{{end}}>{{tf "replaces" .Name}}</option>{{end}}</select></p>
<p style="margin:0 0 8px"><label style="display:flex;flex-direction:column;align-items:stretch;gap:3px"><span class="muted">{{t "nameNew"}}</span><input name="name" value="{{if .KnownAs}}{{.KnownAs}}{{else}}{{.Hostname}}{{end}}" maxlength="63" pattern="[A-Za-z0-9][A-Za-z0-9\-]{0,62}"></label></p>
<p class="muted" style="margin:0 0 10px">{{t "restoreHelp"}}</p>
<div class="row" style="display:flex;gap:8px"><button class="primary" type="submit">{{t "add"}}</button>
<button class="danger" type="submit" formaction="/pair/{{.ID}}/reject" formnovalidate>{{t "reject"}}</button></div>
</form></div>
</div>{{end}}</div>{{end}}

{{if eq .Tab "boxes"}}{{if .Pending}}<h2 class="sec">{{t "secBoxes"}}</h2>{{else}}<div style="height:16px"></div>{{end}}
{{if not .Boxes}}<div class="card empty">{{t "none2"}}</div>{{end}}
<div class="grid">{{range .Boxes}}{{$name := .Name}}<div class="card" id="box-{{.Name}}">
<div class="head"><h3>{{.Name}}</h3>
{{if not .Seen}}<span class="pill">{{t "sNever"}}</span>{{else if not (online .Record.Received)}}<span class="pill">{{t "off"}}</span>{{else if .Problems}}<span class="pill warn">{{t "sWarn"}}</span>{{else}}<span class="pill ok">{{t "on"}}</span>{{end}}
<span class="pill plain">{{.Group}}</span>
</div>
{{if not .Seen}}<p class="muted">{{t "never"}}</p>{{else}}
{{if online .Record.Received}}{{range .Problems}}<div class="alert">⚠ {{t (printf "p.%s" .)}}</div>{{end}}{{else}}<div class="info muted" style="margin:10px 0 0">{{t "offHint"}}</div>{{end}}
<div class="tiles">
<div class="tile"><span>{{t "spotify"}}</span>{{if .Record.SpotifyLoggedIn}}<b class="okc" title="{{.Record.SpotifyUser}}">{{if .Record.SpotifyUser}}{{.Record.SpotifyUser}}{{else}}{{t "yes"}}{{end}}</b>{{else}}<b class="warnc">{{t "no"}}</b>{{end}}</div>
<div class="tile"><span>{{t "cards"}}</span><b>{{.Record.Cards}}</b></div>
<div class="tile"><span>{{t "temp"}}</span><b>{{if .Record.TempC}}{{printf "%.0f" .Record.TempC}} °C{{else}}–{{end}}</b></div>
<div class="tile"><span>{{t "uptime"}}</span><b>{{uptime .Record.UptimeSeconds}}</b></div>
</div>
{{if .Record.Playing}}<div class="playing" title="{{.Record.Track}}">♪ {{.Record.Track}}</div>{{end}}
<dl class="facts">
<dt>{{t "seen"}}</dt><dd>{{ago .Record.Received}} <span class="muted">({{clock .Record.Received}})</span></dd>
<dt>{{t "spotifyBackupShort"}}</dt><dd>{{if .Spotify}}✓ {{t "spotifyBackupYes"}} <span class="muted">({{clock .SpotifyAt}})</span>{{else}}<span title="{{t "spotifyBackupNo"}}">{{t "spotifyBackupNoShort"}}</span>{{end}}</dd>
{{if .Record.WLAN}}<dt>{{t "wlan"}}</dt><dd>{{.Record.WLAN}}</dd>{{end}}
<dt>{{t "agent"}}</dt><dd class="mono">{{.Record.AgentVersion}}{{if .Record.ImageVersion}} · {{t "image"}} {{.Record.ImageVersion}}{{end}}</dd>
</dl>{{end}}
<details><summary>{{t "backups"}}<span class="count">{{len .Backups}}</span></summary><div class="body">
{{if .Backups}}<ul class="list">{{range .Backups}}<li><a href="/boxes/{{$name}}/backups/{{.}}">{{backupTime .}}</a></li>{{end}}</ul>{{else}}<p class="muted">{{t "nobackup"}}</p>{{end}}</div></details>
{{if .Record.Errors}}<details><summary>{{t "errors"}}<span class="count">{{len .Record.Errors}}</span></summary><div class="body"><ul class="list">{{range .Record.Errors}}<li><span class="muted mono">{{clock .Time}}</span> {{.Msg}}</li>{{end}}</ul></div></details>{{end}}
<details><summary>{{t "manage"}}</summary><div class="body">
<div class="sub"><h4>{{t "rename"}}</h4><form class="row" method="post" action="/boxes/{{$name}}/rename"><input name="name" value="{{$name}}" maxlength="63" size="16" pattern="[A-Za-z0-9][A-Za-z0-9\-]{0,62}" aria-label="{{t "name"}}"><button type="submit">{{t "rename"}}</button></form></div>
<div class="sub"><h4>{{t "group"}}</h4><form class="row" method="post" action="/boxes/{{$name}}/group"><select name="group" aria-label="{{t "group"}}">{{$cur := .Group}}{{range $.Groups}}<option{{if eq .Name $cur}} selected{{end}}>{{.Name}}</option>{{end}}</select>
<input name="new" maxlength="63" size="12" placeholder="{{t "newGroup"}}" pattern="[A-Za-z0-9][A-Za-z0-9\-]{0,62}"><button type="submit">{{t "move"}}</button></form></div>
<div class="sub"><h4>{{t "remove"}}</h4><p class="muted" style="margin:0 0 6px">{{t "removeHelp"}}</p>
<form class="row" method="post" action="/boxes/{{$name}}/remove"><label><input type="checkbox" name="confirm" value="yes" required> {{t "removeConfirm"}}</label><button class="danger" type="submit">{{t "remove"}}</button></form>
{{if .Serial}}<p class="muted" style="margin:8px 0 0">{{t "serial"}}: <span class="mono">{{.Serial}}</span></p>{{end}}</div>
</div></details>
</div>{{end}}</div>

{{end}}{{if eq .Tab "groups"}}
<p class="muted" style="margin:18px 0 14px;max-width:760px">{{t "groupsHelp"}}</p>
<div class="groups">{{range .Groups}}{{$g := .Name}}<div class="card">
<div class="head"><h3>{{.Name}}</h3>{{if .Sync}}<span class="pill ok">{{t "syncIsOn"}}</span>{{else}}<span class="pill">{{t "syncIsOff"}}</span>{{end}}{{if .Sync}}<span class="when">{{.Cards}} {{t "cards"}}</span>{{end}}</div>
<div class="chips">{{range .Boxes}}<span class="chip">{{.}}</span>{{else}}<span class="muted">–</span>{{end}}</div>
<form class="row" method="post" action="/groups/{{.Name}}/sync"><label><input type="checkbox" name="sync" value="on"{{if .Sync}} checked{{end}}> {{t "syncOn"}}</label><button type="submit">{{t "save"}}</button></form>
{{if .Conflicts}}<div class="alert"><b>{{t "conflicts"}}</b>{{range .Conflicts}}
<form class="row" method="post" action="/groups/{{$g}}/conflict"><input type="hidden" name="id" value="{{.ID}}"><input type="hidden" name="box" value="{{.Box}}">
<span style="flex-basis:100%">{{tf "conflictLine" .ID .Group .Box .Theirs}}</span>
<button type="submit" name="take" value="theirs">{{tf "takeTheirs" .Box}}</button><button type="submit" name="take" value="ours">{{t "keepGroup"}}</button></form>{{end}}</div>{{end}}
{{if .Trash}}<details><summary>{{t "trash"}}<span class="count">{{len .Trash}}</span></summary><div class="body"><ul class="list">{{range .Trash}}
<li><form class="row" method="post" action="/groups/{{$g}}/restore" style="margin:0"><input type="hidden" name="id" value="{{.ID}}"><span style="flex:1;min-width:0">{{.Title}}<br><span class="muted">{{clock .Time}} · {{tf "deletedBy" .By}}</span></span><button type="submit">{{t "restoreCard"}}</button></form></li>{{end}}</ul></div></details>{{end}}
</div>{{end}}</div>

{{end}}{{if eq .Tab "notify"}}<div style="height:16px"></div>
<div class="card"><div class="head"><h3>{{t "notifyWebhook"}}</h3>{{if .Notify}}<span class="pill ok">{{t "notifyActive"}}</span>{{else}}<span class="pill">{{t "notifyInactive"}}</span>{{end}}</div>
{{if .Notify}}<p class="muted">{{t "notifyOn"}}</p><form method="post" action="/notify-test"><button type="submit">{{t "notifyTest"}}</button></form>
{{else}}<p class="muted">{{t "notifyOff"}}</p>{{end}}</div>{{end}}
<footer>{{t "hint"}}</footer>
</main>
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
		"t":      func(k string) string { return pageText[l][k] },
		"tf":     func(k string, a ...any) string { return fmt.Sprintf(pageText[l][k], a...) },
		"ago":    func(t time.Time) string { return since(now.Sub(t), l) },
		"online": func(t time.Time) bool { return isOnline(now, t) },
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
	boxes := s.boxes()
	troubled, first := 0, ""
	for _, b := range boxes {
		if b.Seen && isOnline(now, b.Record.Received) && len(b.Problems) > 0 {
			if troubled == 0 {
				first = b.Name
			}
			troubled++
		}
	}
	groups := s.groupViews()
	conflicts := 0
	for _, g := range groups {
		conflicts += len(g.Conflicts)
	}
	tab := r.URL.Query().Get("tab")
	switch {
	case tab == "groups" || tab == "notify":
	case test != "":
		tab = "notify"
	default:
		tab = "boxes"
	}
	data := map[string]any{"Lang": l, "Tab": tab, "Conflicts": conflicts, "Boxes": boxes, "Troubled": troubled, "FirstTrouble": first, "Pending": s.pendingViews(), "Msg": msg, "Groups": groups,
		"Notify": s.Notify != nil && s.Notify.URL != "", "Test": test}
	if err := tm.Execute(w, data); err != nil {
		s.log().Error("status page", "err", err)
	}
}

// isOnline: boxes report every minute; three missed reports mean "off".
func isOnline(now, seen time.Time) bool { return now.Sub(seen) < 3*time.Minute }

func (s *Server) notifyTest(w http.ResponseWriter, r *http.Request) {
	res := "ok"
	if err := s.Notify.Test(r.Context()); err != nil {
		res = err.Error()
	}
	http.Redirect(w, r, "/?test="+url.QueryEscape(res), http.StatusSeeOther)
}
