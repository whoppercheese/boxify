"use strict";

// ------------------------------------------------------------------ i18n
const I18N = {
  en: {
    connecting: "connecting…", online: "ready", offline: "box not reachable", noSpotify: "Spotify not connected",
    tabNow: "Player", tabCards: "Cards", tabSettings: "Settings", tabMore: "System",
    nothingPlaying: "Nothing playing", paused: "Paused", maxVolumeNote: "Limit: {n} %",
    filterCards: "Filter", newCard: "New card", noCards: "No cards yet. Put a card on the box and tap “New card”.",
    maxVolume: "Maximum volume", startupVolume: "Volume at start", volumeStep: "Volume step (cards and buttons)",
    swipeLock: "Ignore the same card again for (seconds)", idleShutdown: "Switch off after idle minutes (0 = never)",
    soundsEnabled: "Status sounds", clickSound: "Click on every card", save: "Save", saved: "Saved", cancel: "Cancel",
    backup: "Backup", backupHelp: "Cards and settings as a JSON file.", export: "Export", importFile: "Import file",
    phoniebox: "Import from Phoniebox", phonieboxHelp: "Create an archive on the Phoniebox (via SSH) and upload it here:",
    chooseArchive: "Choose archive",
    editCard: "Card", newCardTitle: "New card", cardId: "Card number",
    putCardHint: "Tip: put the card on the box – its number appears here.",
    kindContent: "Music / story", kindCommand: "Command",
    albums: "Albums", playlists: "Playlists", shows: "Podcasts", searchSpotify: "Search Spotify or paste a link",
    title: "Title", resume: "Continue where it stopped", resumeShort: "continues", shuffle: "Shuffle", repeat: "Repeat",
    command: "Command", volumePercent: "Volume (%)",
    cmd_stop: "Stop (pause)", cmd_play_pause: "Play/pause", cmd_next: "Next track", cmd_prev: "Previous track", cmd_vol_up: "Louder", cmd_vol_down: "Quieter",
    cmd_vol_set: "Set volume", cmd_shuffle_toggle: "Shuffle on/off", cmd_random_card: "Random card",
    cmd_pause: "Pause", cmd_resume: "Continue", cmd_: "Nothing",
    buttons: "Buttons", buttonsHelp: "Press a button on the box: it shows up here and lights up. Choose what it does – it applies right away.",
    noButtons: "No button pressed yet. Buttons are optional; wiring and setup: docs/HARDWARE.md.",
    buttonForget: "Forget", buttonForgetConfirm: "Forget this button? When it is pressed again it starts with its default.",
    buttonName: "Button {name}", key_KEY_VOLUMEUP: "Louder button", key_KEY_VOLUMEDOWN: "Quieter button", key_KEY_NEXTSONG: "Next button",
    key_KEY_PREVIOUSSONG: "Back button", key_KEY_PLAYPAUSE: "Play/pause button", key_KEY_STOPCD: "Stop button",
    newCardSeen: "New card {id} detected.", assign: "Assign", play: "Play", edit: "Edit", del: "Delete",
    confirmDelete: "Delete card {id}?", deleted: "Deleted", broken: "not playable",
    pickContent: "Choose something to play (search or paste a link).", searching: "Searching…", noResults: "No results",
    spotifyLogout: "Log out", spotifyLogoutConfirm: "Log out Spotify on this box? Cards stay. Then pair it again, also with another account.", spotifyLoggedOut: "Logged out.",
    spotifyOk: "Connected as {user}.", spotifyWait: "Not connected. Open the link and confirm with the Spotify account of the box:",
    spotifyCode: "Code", spotifyUnknown: "Waiting for Spotify…",
    importDone: "Imported {n} cards", importPreview: "{n} cards found", importApply: "Import", importReplace: "Replace all existing cards",
    importSettings: "Also take over the settings (volume, …)", warnings: "Notes",
    version: "boxify {v}", cardsTotal: "{n} cards", errorPrefix: "Error: ", wrongPin: "Wrong PIN",
    wifi: "WLAN", wifiNetwork: "Network", wifiSsidManual: "or type the network name", wifiPassword: "Password (empty for open networks)",
    wifiAdd: "Add network", wifiConnected: "Connected to {n}", wifiDisconnected: "Not connected", wifiSetup: "Setup mode: the box has opened its own WLAN “{n}”.",
    wifiSaved: "Saved", wifiConnecting: "Saved. The box now connects to the new WLAN – this page will lose the connection. If it fails, the setup WLAN comes back in about a minute.",
    wifiBefore: "Remember for afterwards: once the box is in your WLAN, this page closes by itself. Then connect your phone to your WLAN again and open",
    wifiNext: "Next: connect your phone to {n} again and open {u} (if that doesn't open: look for the device “boxify” in your router's device list).",
    wifiDeleteConfirm: "Forget WLAN {n}?", setupBanner: "Setup mode – add a WLAN", wifiChoose: "— choose —", wifiSearching: "searching …", wifiNoneFound: "no networks found – type the name below",
    wifiSetupWhy: "The box can't find any of its saved WLANs, so it opened its own WLAN “{n}”. Add the WLAN available here.",
    wifiSavedInRange: "in range – password changed?", wifiSavedAway: "not in range", wifiInUse: "in use",
    wifiOpen: "open", wifiKnownHint: "This WLAN is already saved. Saving replaces its password.", wifiUpdate: "Update password",
    companion: "Server", companionHelp: "Optional: a boxify server shows the box's status and keeps backups of cards and settings.",
    companionURL: "Server address", companionToken: "Token", companionOff: "Switch off",
    companionTokenSet: "set – leave empty to keep", companionNone: "Not connected to a server.",
    companionOK: "Connected – last contact {t}.", companionBackup: "Last backup: {t}.", companionErr: "Server not reachable: {e}",
    companionWait: "Saved, contacting the server …",
    companionPair: "Waiting for approval on the server. Open its status page and add this box – it shows the code:",
    companionRejected: "The server {u} rejected this box. Enter its address and save to ask once more.",
    companionSearch: "Looking for a boxify server in the home network …", companionOffState: "Off – the box does not look for a server.",
    companionAddrHelp: "Leave empty: the box finds the server by itself.",
    boxName: "Name", boxNameHelp: "The name counts everywhere: the address in the home network, the Spotify app and the server. Letters, digits and - only. Music stops for a moment while renaming.",
    boxNameSave: "Rename", boxNameAddr: "Address: {url}", boxNameDone: "Renamed. New address: {url}", boxNameTaken: "Another box on the server already has this name.",
    boxNameBad: "Letters, digits and - only (max. 63).", boxNameNoServer: "Server not reachable – name not changed. Try again later or switch the server off.",
    companionKeepSpotify: "Keep the Spotify login on the server",
    companionKeepSpotifyHelp: "A box that is set up again (new SD card) then gets it back and does not need to be paired again. Revoke: Spotify account → Apps / devices.",
    companionSpotifyKept: "Kept on the server: {t}.", companionRestored: "Restored from the server: {t}.",
    companionSync: "Cards are kept in sync with the other boxes of group “{g}” (last: {t}).",
    companionTokenHelp: "Only needed for servers without approval. Usually leave empty.",
    wifiSetupOpenTitle: "Set up the box somewhere else", wifiSetupOpen: "Open setup WLAN now",
    wifiSetupOpenHint: "The box leaves this WLAN and opens “{n}” (password: the one in the box's settings, default boxify-setup). If nobody uses the setup page for 3 minutes, it returns to its saved WLANs.",
    wifiSetupOpenConfirm: "The box leaves the current WLAN now and this page loses the connection. Continue?",
    wifiSetupOpening: "Setup WLAN “{n}” opens in a few seconds. Join it and open http://10.42.0.1/",
    spotifyPairing: "Waiting for Spotify… This can take up to 30 seconds after you confirmed – no need to try again.",
    spotifyDone: "Spotify connected", spotifyOpenAgain: "open the link again",
  },
  de: {
    connecting: "verbinde…", online: "bereit", offline: "Box nicht erreichbar", noSpotify: "Spotify nicht verbunden",
    tabNow: "Wiedergabe", tabCards: "Karten", tabSettings: "Einstellungen", tabMore: "System",
    nothingPlaying: "Es läuft nichts", paused: "Pausiert", maxVolumeNote: "Grenze: {n} %",
    filterCards: "Filtern", newCard: "Neue Karte", noCards: "Noch keine Karten. Karte auf die Box legen und „Neue Karte“ tippen.",
    maxVolume: "Maximale Lautstärke", startupVolume: "Lautstärke beim Start", volumeStep: "Lautstärke-Schritt (Karten und Tasten)",
    swipeLock: "Gleiche Karte ignorieren für (Sekunden)", idleShutdown: "Ausschalten nach Minuten ohne Musik (0 = nie)",
    soundsEnabled: "Signaltöne", clickSound: "Klick bei jeder Karte", save: "Speichern", saved: "Gespeichert", cancel: "Abbrechen",
    backup: "Sicherung", backupHelp: "Karten und Einstellungen als JSON-Datei.", export: "Exportieren", importFile: "Datei importieren",
    phoniebox: "Aus Phoniebox übernehmen", phonieboxHelp: "Auf der Phoniebox (per SSH) ein Archiv erstellen und hier hochladen:",
    chooseArchive: "Archiv wählen",
    editCard: "Karte", newCardTitle: "Neue Karte", cardId: "Kartennummer",
    putCardHint: "Tipp: Karte auf die Box legen – die Nummer erscheint hier.",
    kindContent: "Musik / Hörspiel", kindCommand: "Befehl",
    albums: "Alben", playlists: "Playlists", shows: "Podcasts", searchSpotify: "Spotify durchsuchen oder Link einfügen",
    title: "Titel", resume: "Dort weitermachen, wo aufgehört wurde", resumeShort: "macht weiter", shuffle: "Zufällige Reihenfolge", repeat: "Wiederholen",
    command: "Befehl", volumePercent: "Lautstärke (%)",
    cmd_stop: "Stopp (Pause)", cmd_play_pause: "Abspielen/Pause", cmd_next: "Nächster Titel", cmd_prev: "Vorheriger Titel", cmd_vol_up: "Lauter", cmd_vol_down: "Leiser",
    cmd_vol_set: "Lautstärke setzen", cmd_shuffle_toggle: "Zufall an/aus", cmd_random_card: "Zufällige Karte",
    cmd_pause: "Pause", cmd_resume: "Weiterspielen", cmd_: "Nichts",
    buttons: "Tasten", buttonsHelp: "Drück eine Taste an der Box: Sie erscheint hier und leuchtet kurz auf. Dann auswählen, was sie tut – gilt sofort.",
    noButtons: "Noch keine Taste gedrückt. Tasten sind optional; Verkabelung und Einrichtung: docs/HARDWARE.md.",
    buttonForget: "Vergessen", buttonForgetConfirm: "Diese Taste vergessen? Beim nächsten Drücken hat sie wieder ihre Standardbelegung.",
    buttonName: "Taste {name}", key_KEY_VOLUMEUP: "Lauter-Taste", key_KEY_VOLUMEDOWN: "Leiser-Taste", key_KEY_NEXTSONG: "Weiter-Taste",
    key_KEY_PREVIOUSSONG: "Zurück-Taste", key_KEY_PLAYPAUSE: "Play/Pause-Taste", key_KEY_STOPCD: "Stopp-Taste",
    newCardSeen: "Neue Karte {id} erkannt.", assign: "Zuordnen", play: "Abspielen", edit: "Bearbeiten", del: "Löschen",
    confirmDelete: "Karte {id} löschen?", deleted: "Gelöscht", broken: "nicht abspielbar",
    pickContent: "Bitte etwas zum Abspielen wählen (suchen oder Link einfügen).", searching: "Suche…", noResults: "Nichts gefunden",
    spotifyLogout: "Abmelden", spotifyLogoutConfirm: "Spotify auf dieser Box abmelden? Die Karten bleiben. Danach neu koppeln, auch mit einem anderen Konto.", spotifyLoggedOut: "Abgemeldet.",
    spotifyOk: "Verbunden als {user}.", spotifyWait: "Nicht verbunden. Link öffnen und mit dem Spotify-Konto der Box bestätigen:",
    spotifyCode: "Code", spotifyUnknown: "Warte auf Spotify…",
    importDone: "{n} Karten übernommen", importPreview: "{n} Karten gefunden", importApply: "Übernehmen", importReplace: "Alle vorhandenen Karten ersetzen",
    importSettings: "Auch die Einstellungen übernehmen (Lautstärke, …)", warnings: "Hinweise",
    version: "boxify {v}", cardsTotal: "{n} Karten", errorPrefix: "Fehler: ", wrongPin: "Falsche PIN",
    wifi: "WLAN", wifiNetwork: "Netzwerk", wifiSsidManual: "oder Netzwerkname eintippen", wifiPassword: "Passwort (leer bei offenen Netzen)",
    wifiAdd: "WLAN hinzufügen", wifiConnected: "Verbunden mit {n}", wifiDisconnected: "Nicht verbunden", wifiSetup: "Einrichtungsmodus: Die Box hat ein eigenes WLAN „{n}“ geöffnet.",
    wifiSaved: "Gespeichert", wifiConnecting: "Gespeichert. Die Box verbindet sich jetzt mit dem neuen WLAN – diese Seite verliert die Verbindung. Klappt es nicht, ist das Einrichtungs-WLAN nach etwa einer Minute wieder da.",
    wifiBefore: "Merk dir für danach: Sobald die Box in deinem WLAN ist, schließt sich diese Seite von selbst. Dann Handy wieder mit deinem WLAN verbinden und öffnen:",
    wifiNext: "Danach: Handy wieder mit {n} verbinden und {u} öffnen (klappt das nicht: Gerät „boxify“ in der Geräteliste deines Routers suchen).",
    wifiDeleteConfirm: "WLAN {n} vergessen?", setupBanner: "Einrichtungsmodus – WLAN hinzufügen", wifiChoose: "— auswählen —", wifiSearching: "suche …", wifiNoneFound: "keine Netze gefunden – Namen unten eintippen",
    wifiSetupWhy: "Die Box findet keins ihrer gespeicherten WLANs und hat deshalb ein eigenes WLAN „{n}“ geöffnet. Trag hier das WLAN ein, das es hier gibt.",
    wifiSavedInRange: "in Reichweite – Passwort geändert?", wifiSavedAway: "nicht in Reichweite", wifiInUse: "verbunden",
    wifiOpen: "offen", wifiKnownHint: "Dieses WLAN ist schon gespeichert. Speichern ersetzt das Passwort.", wifiUpdate: "Passwort aktualisieren",
    companion: "Server", companionHelp: "Optional: Ein boxify-Server zeigt den Zustand der Box und bewahrt Sicherungen der Karten und Einstellungen auf.",
    companionURL: "Server-Adresse", companionToken: "Token", companionOff: "Ausschalten",
    companionTokenSet: "gesetzt – leer lassen zum Behalten", companionNone: "Mit keinem Server verbunden.",
    companionOK: "Verbunden – zuletzt gemeldet {t}.", companionBackup: "Letzte Sicherung: {t}.", companionErr: "Server nicht erreichbar: {e}",
    companionWait: "Gespeichert, melde mich beim Server …",
    companionPair: "Warte auf Freigabe am Server. Dessen Statusseite öffnen und diese Box aufnehmen – dort steht derselbe Code:",
    companionRejected: "Der Server {u} hat diese Box abgelehnt. Seine Adresse eintragen und speichern, um noch einmal zu fragen.",
    companionSearch: "Suche nach einem boxify-Server im Heimnetz …", companionOffState: "Aus – die Box sucht keinen Server.",
    companionAddrHelp: "Leer lassen: Die Box findet den Server selbst.",
    boxName: "Name", boxNameHelp: "Der Name gilt überall: Adresse im Heimnetz, Spotify-App und Server. Nur Buchstaben, Ziffern und -. Beim Umbenennen stoppt die Musik kurz.",
    boxNameSave: "Umbenennen", boxNameAddr: "Adresse: {url}", boxNameDone: "Umbenannt. Neue Adresse: {url}", boxNameTaken: "Diesen Namen hat schon eine andere Box auf dem Server.",
    boxNameBad: "Nur Buchstaben, Ziffern und - (max. 63).", boxNameNoServer: "Server nicht erreichbar – Name nicht geändert. Später nochmal versuchen oder den Server abschalten.",
    companionKeepSpotify: "Spotify-Anmeldung auf dem Server sichern",
    companionKeepSpotifyHelp: "Eine neu aufgesetzte Box (neue SD-Karte) bekommt sie dann zurück und muss nicht neu gekoppelt werden. Widerrufen: Spotify-Konto → Apps/Geräte.",
    companionSpotifyKept: "Auf dem Server gesichert: {t}.", companionRestored: "Vom Server wiederhergestellt: {t}.",
    companionSync: "Karten werden mit den anderen Boxen der Gruppe „{g}“ abgeglichen (zuletzt: {t}).",
    companionTokenHelp: "Nur für Server ohne Freigabe nötig. Normalerweise leer lassen.",
    wifiSetupOpenTitle: "Box woanders einrichten", wifiSetupOpen: "Einrichtungs-WLAN jetzt öffnen",
    wifiSetupOpenHint: "Die Box verlässt dieses WLAN und öffnet „{n}“ (Passwort wie in den Box-Einstellungen, Standard boxify-setup). Benutzt 3 Minuten lang niemand die Einrichtungsseite, kehrt sie zu ihren gespeicherten WLANs zurück.",
    wifiSetupOpenConfirm: "Die Box verlässt jetzt das aktuelle WLAN, diese Seite verliert die Verbindung. Weiter?",
    wifiSetupOpening: "Das Einrichtungs-WLAN „{n}“ geht in ein paar Sekunden auf. Verbinden und http://10.42.0.1/ öffnen.",
    spotifyPairing: "Warte auf Spotify… Nach dem Bestätigen kann das bis zu 30 Sekunden dauern – nicht nochmal versuchen.",
    spotifyDone: "Spotify verbunden", spotifyOpenAgain: "Link nochmal öffnen",
  },
};
const LANG = (navigator.language || "en").toLowerCase().startsWith("de") ? "de" : "en";
function t(key, vars) {
  let s = (I18N[LANG][key] ?? I18N.en[key] ?? key);
  for (const [k, v] of Object.entries(vars || {})) s = s.replace("{" + k + "}", v);
  return s;
}
function applyI18n(root = document) {
  document.documentElement.lang = LANG;
  root.querySelectorAll("[data-i18n]").forEach(el => { el.textContent = t(el.dataset.i18n); });
  root.querySelectorAll("[data-i18n-ph]").forEach(el => { el.placeholder = t(el.dataset.i18nPh); });
}

// ------------------------------------------------------------------ helpers
const $ = (s, r = document) => r.querySelector(s);
function el(tag, attrs = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (v !== undefined && v !== null && v !== false) e.setAttribute(k, v === true ? "" : v);
  }
  for (const c of children.flat()) if (c !== null && c !== undefined) e.append(c.nodeType ? c : String(c));
  return e;
}
// icon("play") -> <svg><use href="#i-play"></svg> (sprite in index.html)
function icon(name, cls) {
  const ns = "http://www.w3.org/2000/svg";
  const s = document.createElementNS(ns, "svg");
  s.setAttribute("class", "i" + (cls ? " " + cls : "")); s.setAttribute("aria-hidden", "true");
  const u = document.createElementNS(ns, "use"); u.setAttribute("href", "#i-" + name);
  s.append(u); return s;
}
function safeImg(url) { return /^https:\/\/([a-z0-9-]+\.)*(scdn\.co|spotifycdn\.com)\//.test(url || "") ? url : null; }
let toastTimer;
function toast(msg) {
  const tEl = $("#toast"); tEl.textContent = msg; tEl.hidden = false;
  clearTimeout(toastTimer); toastTimer = setTimeout(() => { tEl.hidden = true; }, 2600);
}
function fmtTime(ms) { const s = Math.floor((ms || 0) / 1000); return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0"); }

// ------------------------------------------------------------------ API
let pin = localStorage.getItem("boxify-pin") || "";
async function api(method, path, body, raw) {
  const headers = {};
  if (pin) headers["X-Boxify-Pin"] = pin;
  let payload;
  if (raw) payload = body;
  else if (body !== undefined) { headers["Content-Type"] = "application/json"; payload = JSON.stringify(body); }
  const res = await fetch("api/v1" + path, { method, headers, body: payload });
  if (res.status === 401) { await askPin(); return api(method, path, body, raw); }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) { const e = new Error(data.error || res.statusText); e.status = res.status; throw e; }
  return data;
}
function askPin() {
  return new Promise(resolve => {
    const d = $("#pin-dialog");
    if (d.open) { d.addEventListener("close", resolve, { once: true }); return; }
    d.addEventListener("close", () => {
      pin = $("#pin-input").value.trim();
      localStorage.setItem("boxify-pin", pin);
      resolve();
    }, { once: true });
    d.showModal();
  });
}

// ------------------------------------------------------------------ tabs
document.querySelectorAll(".tabs button").forEach(b => b.addEventListener("click", () => showTab(b.dataset.tab)));
function showTab(name) {
  document.querySelectorAll(".tabs button").forEach(b => b.classList.toggle("active", b.dataset.tab === name));
  document.querySelectorAll(".tab").forEach(s => s.classList.toggle("active", s.id === "tab-" + name));
  if (name === "cards") loadCards();
  if (name === "settings") { loadSettings(); loadButtons(); }
  if (name === "more") loadMore();
}

// ------------------------------------------------------------------ state polling
let state = null, settings = null, cards = [], dismissedSeen = sessionStorage.getItem("boxify-dismissed") || "";
let pollTimer = null;
// poll is also called right after actions; one timer keeps it a single loop.
async function poll() {
  clearTimeout(pollTimer);
  try {
    const data = await api("GET", "/state");
    state = data.state; state.track = data.track; state.user = data.user; state.version = data.version;
    state.name = data.name; state.rename = data.rename;
    if (data.name) { $(".brand span").textContent = data.name; document.title = data.name; }
    renderState();
  } catch (e) {
    $("#conn").textContent = t("offline"); $("#conn").className = "pill bad";
  }
  clearTimeout(pollTimer);
  pollTimer = setTimeout(poll, document.hidden ? 8000 : 2000);
}
function renderState() {
  const s = state;
  const conn = $("#conn");
  conn.textContent = s.logged_in ? t("online") : (pairingSince ? t("connecting") : t("noSpotify"));
  conn.className = "pill " + (s.logged_in ? "ok" : "bad");

  const tr = s.track;
  const cover = safeImg(tr && tr.album_cover_url);
  $("#np-cover").hidden = !cover; if (cover && $("#np-cover").src !== cover) $("#np-cover").src = cover;
  $("#np-cover-ph").hidden = !!cover;
  const active = !s.stopped && tr;
  $("#np-title").textContent = active ? tr.name : t("nothingPlaying");
  $("#np-sub").textContent = active ? [(tr.artist_names || []).join(", "), tr.album_name].filter(Boolean).join(" · ") + (s.paused ? " — " + t("paused") : "") : "";
  const card = cards.find(c => c.id === s.active_card);
  $("#np-card").replaceChildren(...(active && s.active_card ? [icon("card", "sm"), " " + (card && card.title ? card.title : s.active_card)] : []));
  $("#np-progress").style.width = active && tr.duration ? Math.min(100, 100 * tr.position / tr.duration) + "%" : "0";
  const pp = s.playing ? "pause" : "play";
  if ($("#btn-playpause").dataset.icon !== pp) { $("#btn-playpause").dataset.icon = pp; $("#btn-playpause").replaceChildren(icon(pp)); }

  const vol = $("#vol");
  vol.max = s.max_volume;
  if (document.activeElement !== vol) vol.value = s.volume;
  $("#vol-val").textContent = vol.value + " %";
  $("#vol-max").textContent = t("maxVolumeNote", { n: s.max_volume });
  $("#version").textContent = t("version", { v: s.version });

  // editor: fill in the card number when a card is put on the box
  const ed = $("#editor");
  if (ed.open && s.last_seen && s.last_seen.id && s.last_seen.at !== editorSeenAt && !editingExisting) {
    $("#editor-form").id.value = s.last_seen.id;
    editorSeenAt = s.last_seen.at;
  }
  renderBanners();
  // buttons: a press shows up (and lights up) in the settings tab
  const lb = s.last_button;
  if (lb && lb.at && lb.at !== buttonSeenAt) {
    const first = buttonSeenAt === undefined;
    buttonSeenAt = lb.at;
    if (!first && $("#tab-settings").classList.contains("active")) loadButtons(lb.code);
  }
}
function renderBanners() {
  const b = $("#banners"); b.replaceChildren();
  const s = state; if (!s) return;
  if (wifiSetup) {
    b.append(el("div", { class: "banner" }, el("span", {}, t("setupBanner")),
      el("button", { class: "primary", onclick: () => showTab("more") }, "WLAN ", icon("arrow", "sm"))));
  } else if (!s.logged_in) {
    b.append(el("div", { class: "banner bad" }, el("span", {}, t("noSpotify")),
      el("button", { onclick: () => showTab("more") }, "Spotify ", icon("arrow", "sm"))));
  }
  const seen = s.last_seen;
  if (seen && seen.id && seen.id !== dismissedSeen && !cards.some(c => c.id === seen.id) &&
      Date.now() - Date.parse(seen.at) < 15 * 60 * 1000 && !$("#editor").open) {
    b.append(el("div", { class: "banner" },
      el("span", {}, t("newCardSeen", { id: seen.id })),
      el("span", {},
        el("button", { class: "primary", onclick: () => openEditor({ id: seen.id }) }, t("assign")), " ",
        el("button", { "aria-label": "close", onclick: () => { dismissedSeen = seen.id; sessionStorage.setItem("boxify-dismissed", seen.id); renderBanners(); } }, icon("close")))));
  }
}

// ------------------------------------------------------------------ player
document.querySelectorAll("[data-cmd]").forEach(b => b.addEventListener("click", () => player(b.dataset.cmd)));
$("#btn-playpause").addEventListener("click", () => player(state && state.playing ? "pause" : "resume"));
async function player(cmd, body) {
  try { await api("POST", "/player/" + cmd, body); setTimeout(poll, 300); }
  catch (e) { toast(t("errorPrefix") + e.message); }
}
let volTimer;
$("#vol").addEventListener("input", e => {
  $("#vol-val").textContent = e.target.value + " %";
  clearTimeout(volTimer);
  volTimer = setTimeout(() => player("volume", { volume: Number(e.target.value) }), 150);
});

// ------------------------------------------------------------------ cards
async function loadCards() {
  try { cards = (await api("GET", "/cards")).cards; renderCards(); }
  catch (e) { toast(t("errorPrefix") + e.message); }
}
$("#card-filter").addEventListener("input", renderCards);
function cmdLabel(c) { return t("cmd_" + c.command) + (c.command === "vol_set" ? " " + c.arg + " %" : ""); }
function renderCards() {
  const q = $("#card-filter").value.trim().toLowerCase();
  const list = $("#card-list"); list.replaceChildren();
  const shown = cards.filter(c => !q || (c.title || "").toLowerCase().includes(q) || c.id.includes(q));
  $("#cards-empty").hidden = cards.length > 0;
  for (const c of shown) {
    const img = safeImg(c.cover);
    const badges = [];
    if (c.kind === "content") {
      if (c.resume) badges.push(el("span", { class: "badge" }, icon("resume", "sm"), " " + t("resumeShort")));
      if (c.shuffle) badges.push(el("span", { class: "badge", title: t("shuffle") }, icon("shuffle", "sm")));
      if (c.repeat) badges.push(el("span", { class: "badge", title: t("repeat") }, icon("repeat", "sm")));
      if (c.broken) badges.push(el("span", { class: "badge warn" }, t("broken")));
    } else badges.push(el("span", { class: "badge" }, t("kindCommand")));
    list.append(el("li", {},
      img ? el("img", { src: img, alt: "", loading: "lazy" }) : el("div", { class: "thumb" }, icon(c.kind === "command" ? "command" : "music")),
      el("div", { class: "meta" },
        el("div", {}, c.kind === "command" ? cmdLabel(c) : (c.title || c.uri)),
        el("div", { class: "muted small mono" }, c.id),
        el("div", { class: "badges" }, badges)),
      el("div", { class: "actions" },
        c.kind === "content" ? el("button", { title: t("play"), "aria-label": t("play"), onclick: () => testCard(c.id) }, icon("play")) : null,
        el("button", { title: t("edit"), "aria-label": t("edit"), onclick: () => openEditor(c) }, icon("edit")),
        el("button", { class: "danger", title: t("del"), "aria-label": t("del"), onclick: () => deleteCard(c) }, icon("trash")))));
  }
}
async function testCard(id) {
  try { await api("POST", "/card", { card_id: id }); setTimeout(poll, 300); showTab("now"); }
  catch (e) { toast(t("errorPrefix") + e.message); }
}
async function deleteCard(c) {
  if (!confirm(t("confirmDelete", { id: c.id }))) return;
  try { await api("DELETE", "/cards/" + encodeURIComponent(c.id)); toast(t("deleted")); loadCards(); }
  catch (e) { toast(t("errorPrefix") + e.message); }
}

// ------------------------------------------------------------------ editor
let editingExisting = false, editorSeenAt = null;
$("#btn-new-card").addEventListener("click", () => {
  // take over a card that was just put on the box and is not assigned yet
  const seen = state && state.last_seen;
  const fresh = seen && seen.id && !cards.some(c => c.id === seen.id) && Date.now() - Date.parse(seen.at) < 15 * 60 * 1000;
  openEditor(fresh ? { id: seen.id } : {});
});
$("#editor").addEventListener("close", renderBanners);
$("#ed-cancel").addEventListener("click", () => $("#editor").close());
function openEditor(c) {
  const f = $("#editor-form");
  editingExisting = !!(c.id && cards.some(x => x.id === c.id));
  editorSeenAt = state && state.last_seen ? state.last_seen.at : null;
  f.reset();
  $("#editor-title").textContent = editingExisting ? t("editCard") : t("newCardTitle");
  f.id.value = c.id || "";
  f.id.readOnly = editingExisting;
  $("#editor-hint").hidden = editingExisting;
  f.kind.value = c.kind || "content";
  f.uri.value = c.uri || ""; f.cover.value = c.cover || ""; f.title.value = c.title || "";
  f.resume.checked = !!c.resume; f.shuffle.checked = !!c.shuffle; f.repeat.checked = !!c.repeat;
  f.command.value = c.command || "stop"; f.arg.value = c.arg || 30;
  $("#search-q").value = ""; $("#search-results").replaceChildren();
  $("#editor-error").hidden = true;
  showPicked(c.uri ? { uri: c.uri, name: c.title, image_url: c.cover } : null);
  syncKind();
  $("#editor").showModal();
  renderBanners();
}
function syncKind() {
  const f = $("#editor-form");
  $("#ed-content").hidden = f.kind.value !== "content";
  $("#ed-command").hidden = f.kind.value !== "command";
  $("#ed-arg").hidden = f.command.value !== "vol_set";
}
$("#editor-form").addEventListener("change", syncKind);
function showPicked(item) {
  const p = $("#picked");
  if (!item || !item.uri) { p.hidden = true; return; }
  p.hidden = false;
  const img = safeImg(item.image_url);
  $("#picked-cover").hidden = !img; if (img) $("#picked-cover").src = img;
  $("#picked-title").textContent = item.name || "";
  $("#picked-uri").textContent = item.uri;
}
function pick(item) {
  const f = $("#editor-form");
  f.uri.value = item.uri; f.cover.value = safeImg(item.image_url) || "";
  if (item.name) f.title.value = item.name;
  // podcasts: continue where it stopped by default. Albums stay off – audio
  // plays (Hörspiele) and music are both albums on Spotify.
  if (!editingExisting) f.resume.checked = /^spotify:(show|episode):/.test(item.uri);
  showPicked(item);
  $("#search-results").replaceChildren();
}
let searchTimer, searchSeq = 0;
$("#search-q").addEventListener("input", () => { clearTimeout(searchTimer); searchTimer = setTimeout(runSearch, 350); });
$("#search-type").addEventListener("change", runSearch);
async function runSearch() {
  const q = $("#search-q").value.trim();
  const box = $("#search-results");
  if (!q) { box.replaceChildren(); return; }
  const seq = ++searchSeq;
  box.replaceChildren(el("p", { class: "muted small" }, t("searching")));
  try {
    if (/^(https:\/\/open\.spotify\.com\/|spotify:)/.test(q)) {
      const r = await api("GET", "/spotify/resolve?link=" + encodeURIComponent(q));
      if (seq !== searchSeq) return;
      pick({ uri: r.uri, name: r.title || "", image_url: r.cover });
      return;
    }
    const r = await api("GET", "/spotify/search?type=" + $("#search-type").value + "&q=" + encodeURIComponent(q));
    if (seq !== searchSeq) return;
    box.replaceChildren();
    if (!r.items.length) box.append(el("p", { class: "muted small" }, t("noResults")));
    for (const it of r.items) {
      const img = safeImg(it.image_url);
      const sub = (it.artist_names || []).join(", ") || it.owner_username || "";
      box.append(el("button", { type: "button", onclick: () => pick(it) },
        img ? el("img", { src: img, alt: "", loading: "lazy" }) : null,
        el("div", {}, it.name), el("div", { class: "muted" }, sub + (it.year ? " · " + it.year : ""))));
    }
  } catch (e) {
    if (seq === searchSeq) box.replaceChildren(el("p", { class: "error small" }, t("errorPrefix") + e.message));
  }
}
$("#editor-form").addEventListener("submit", async ev => {
  ev.preventDefault();
  const f = ev.target;
  const err = $("#editor-error");
  const card = { kind: f.kind.value };
  if (card.kind === "content") {
    if (!f.uri.value) { err.textContent = t("pickContent"); err.hidden = false; return; }
    Object.assign(card, { uri: f.uri.value, title: f.title.value.trim(), cover: f.cover.value,
      resume: f.resume.checked, shuffle: f.shuffle.checked, repeat: f.repeat.checked });
  } else {
    Object.assign(card, { command: f.command.value, title: t("cmd_" + f.command.value) });
    if (card.command === "vol_set") card.arg = Number(f.arg.value);
  }
  if (!f.id.reportValidity()) return;
  try {
    await api("PUT", "/cards/" + encodeURIComponent(f.id.value.trim()), card);
    $("#editor").close(); toast(t("saved")); loadCards();
  } catch (e) { err.textContent = t("errorPrefix") + e.message; err.hidden = false; }
});

// ------------------------------------------------------------------ settings
async function loadSettings() {
  try {
    settings = await api("GET", "/settings");
    const f = $("#settings-form");
    for (const [k, v] of Object.entries(settings)) {
      const i = f.elements[k]; if (!i) continue;
      if (i.type === "checkbox") i.checked = v; else i.value = v;
    }
    syncOutputs();
  } catch (e) { toast(t("errorPrefix") + e.message); }
}
function syncOutputs() {
  const f = $("#settings-form");
  f.querySelectorAll("output").forEach(o => { o.textContent = f.elements[o.dataset.for].value + " %"; });
  f.elements.startup_volume.max = f.elements.max_volume.value;
}
$("#settings-form").addEventListener("input", syncOutputs);
$("#settings-form").addEventListener("submit", async ev => {
  ev.preventDefault();
  const f = ev.target, body = {};
  for (const i of f.elements) {
    if (!i.name) continue;
    body[i.name] = i.type === "checkbox" ? i.checked : Number(i.value);
  }
  try { await api("PUT", "/settings", body); toast(t("saved")); }
  catch (e) { toast(t("errorPrefix") + e.message); }
});

// ------------------------------------------------------------------ buttons
let buttonSeenAt; // undefined until the first state
async function loadButtons(flash) {
  try {
    const data = await api("GET", "/buttons");
    const list = $("#button-list"); list.replaceChildren();
    $("#buttons-empty").hidden = data.buttons.length > 0;
    for (const b of data.buttons) {
      const name = (I18N[LANG]["key_" + b.name] ?? I18N.en["key_" + b.name]) ? t("key_" + b.name) : t("buttonName", { name: b.name.replace(/^KEY_/, "") });
      const sel = el("select", { "aria-label": name },
        ...data.commands.map(c => el("option", { value: c }, t("cmd_" + c))));
      sel.value = b.command;
      sel.addEventListener("change", async () => {
        try { await api("PUT", "/buttons/" + b.code, { command: sel.value }); toast(t("saved")); }
        catch (e) { toast(t("errorPrefix") + e.message); sel.value = b.command; }
      });
      const li = el("li", { class: b.code === flash ? "flash" : "" },
        el("div", { class: "thumb" }, icon("command")),
        el("div", { class: "meta" }, el("div", {}, name), sel),
        el("div", { class: "actions" },
          el("button", { class: "danger", title: t("buttonForget"), "aria-label": t("buttonForget"), onclick: () => forgetButton(b) }, icon("trash"))));
      list.append(li);
      if (b.code === flash) li.scrollIntoView({ block: "nearest", behavior: "smooth" });
    }
  } catch (e) { toast(t("errorPrefix") + e.message); }
}
async function forgetButton(b) {
  if (!confirm(t("buttonForgetConfirm"))) return;
  try { await api("DELETE", "/buttons/" + b.code); loadButtons(); }
  catch (e) { toast(t("errorPrefix") + e.message); }
}

// ------------------------------------------------------------------ more
// Refreshes every 5 s while the tab is open: after the box changed WLAN,
// "opening setup WLAN" / "connecting" notes go away once it is back.
let wifiTimer = null, wifiNoteUntil = 0;
async function loadWifi(scan) {
  clearTimeout(wifiTimer);
  // other tabs too (slower): the setup-mode banner must go away when the box is back
  wifiTimer = setTimeout(() => loadWifi(false), $("#tab-more").classList.contains("active") ? 5000 : 15000);
  let w;
  try { w = await api("GET", "/wifi"); } catch (e) { return; }
  $("#wifi-card").hidden = !w.available;
  if (!w.available) return;
  wifiHost = w.host || wifiHost;
  w.saved = w.saved || [];
  wifiSetup = w.setup_mode; wifiSavedList = w.saved; wifiSetupSSID = w.setup_ssid;
  $("#wifi-open-setup").closest("details").hidden = w.setup_mode;
  $("#wifi-open-setup").closest("details").querySelector("p").textContent = t("wifiSetupOpenHint", { n: w.setup_ssid });
  const st = $("#wifi-status");
  if (Date.now() < wifiNoteUntil) return; // keep the "switching WLAN" note until the box really switched
  st.replaceChildren();
  if (w.setup_mode) {
    st.append(el("p", { class: "hint" }, t("wifiSetupWhy", { n: w.setup_ssid })));
    st.append(el("p", { class: "next-url" }, t("wifiBefore") + " ", el("strong", {}, localURL())));
  }
  else st.append(el("p", {}, w.status.state === "connected" ? t("wifiConnected", { n: (w.saved.find(x => x.name === w.status.connection) || {}).ssid || w.status.connection }) : t("wifiDisconnected")));
  const ul = $("#wifi-saved"); ul.replaceChildren();
  for (const n of w.saved) {
    ul.append(el("li", {}, el("div", { class: "thumb" }, icon("wifi")),
      el("div", { class: "meta" }, el("div", {}, n.ssid || n.name), el("div", { class: "muted small", "data-ssid": n.ssid },
        n.active ? t("wifiInUse") : (w.setup_mode ? (wifiSeen.has(n.ssid) ? t("wifiSavedInRange") : t("wifiSavedAway")) : ""))),
      el("div", { class: "actions" }, el("button", { class: "danger", "aria-label": t("del"), onclick: async () => {
        if (!confirm(t("wifiDeleteConfirm", { n: n.ssid || n.name }))) return;
        try { await api("DELETE", "/wifi/" + encodeURIComponent(n.name)); loadWifi(); } catch (e) { toast(t("errorPrefix") + e.message); }
      } }, icon("trash")))));
  }
  if (scan !== false) scanWifi();
}
let wifiSetup = false, wifiSavedList = [], wifiSetupSSID = "boxify-setup", wifiSeen = new Set(), wifiHost = "";
function localURL() { return "http://" + (wifiHost || "boxify") + ".local/"; }
function updateKnownHint() {
  const known = wifiSavedList.some(n => n.ssid === $("#wifi-ssid").value.trim());
  $("#wifi-known-hint").hidden = !known;
  $("#wifi-submit").textContent = known ? t("wifiUpdate") : t("wifiAdd");
}
$("#wifi-ssid").addEventListener("input", updateKnownHint);
$("#wifi-open-setup").addEventListener("click", async () => {
  if (!confirm(t("wifiSetupOpenConfirm"))) return;
  try {
    const r = await api("POST", "/wifi/setup");
    $("#wifi-status").replaceChildren(el("p", { class: "hint" }, t("wifiSetupOpening", { n: r.ssid })));
    wifiNoteUntil = Date.now() + 30000;
  } catch (e) { toast(t("errorPrefix") + e.message); }
});
async function scanWifi(again) {
  const sel = $("#wifi-ssid-select");
  if (sel.options.length <= 1) sel.replaceChildren(el("option", { value: "" }, t("wifiSearching")));
  try {
    const r = await api("GET", "/wifi/scan");
    r.networks = r.networks || [];
    wifiSeen = new Set(r.networks.map(n => n.ssid));
    if (wifiSetup) { // saved networks that are visible: likely a changed password
      document.querySelectorAll("#wifi-saved [data-ssid]").forEach(d => {
        if (wifiSeen.has(d.dataset.ssid) && d.textContent !== t("wifiInUse")) d.textContent = t("wifiSavedInRange");
      });
    }
    if (!r.networks.length && !again) { setTimeout(() => scanWifi(true), 3000); return; } // radio may still be busy
    sel.replaceChildren(el("option", { value: "" }, t(r.networks.length ? "wifiChoose" : "wifiNoneFound")),
      r.networks.map(n => el("option", { value: n.ssid }, n.ssid + "  (" + n.signal + "%" + (n.security ? "" : ", " + t("wifiOpen")) + ")")));
  } catch (e) { sel.replaceChildren(el("option", { value: "" }, t("wifiNoneFound"))); }
}
$("#wifi-rescan").addEventListener("click", () => scanWifi());
$("#wifi-ssid-select").addEventListener("change", e => { if (e.target.value) { $("#wifi-ssid").value = e.target.value; updateKnownHint(); } });
$("#wifi-form").addEventListener("submit", async ev => {
  ev.preventDefault();
  const f = ev.target;
  const ssid = f.ssid.value.trim();
  const inSetup = wifiSetup;
  try {
    let r;
    try { r = await api("POST", "/wifi", { ssid: f.ssid.value.trim(), password: f.password.value }); }
    catch (e) {
      // In setup mode the box leaves its own WLAN right after saving; a lost
      // connection then means "switching", not an error.
      if (!inSetup || e.status) throw e;
      r = { connecting: true };
    }
    f.reset(); updateKnownHint();
    if (r.connecting) {
      $("#wifi-status").replaceChildren(el("p", { class: "hint" }, t("wifiConnecting")), el("p", { class: "hint" }, t("wifiNext", { n: ssid, u: localURL() })));
      wifiNoteUntil = Date.now() + 30000;
    }
    else { toast(t("wifiSaved")); loadWifi(false); }
  } catch (e) { toast(t("errorPrefix") + e.message); }
});

// Spotify pairing: once the link was opened, show "waiting" (not "not
// connected") and check every 1.5 s, so nobody pairs twice.
let pairingSince = 0, spotifyTimer = null;
async function loadSpotify() {
  clearTimeout(spotifyTimer);
  const box = $("#spotify-status");
  const again = () => { spotifyTimer = setTimeout(() => { if ($("#tab-more").classList.contains("active")) loadSpotify(); }, pairingSince ? 1500 : 4000); };
  try {
    const s = (await api("GET", "/state")).state;
    if (s.logged_in) {
      box.replaceChildren(el("p", {}, t("spotifyOk", { user: (state && state.user) || "Spotify" })),
        el("button", { type: "button", onclick: async () => {
          if (!confirm(t("spotifyLogoutConfirm"))) return;
          try { await api("POST", "/spotify/logout"); toast(t("spotifyLoggedOut")); setTimeout(loadSpotify, 3000); }
          catch (e) { toast(t("errorPrefix") + e.message); }
        } }, t("spotifyLogout")));
      if (pairingSince) { pairingSince = 0; toast(t("spotifyDone")); poll(); }
      return;
    }
    const a = await api("GET", "/spotify/auth");
    const link = a.waiting ? el("a", { href: a.url, target: "_blank", rel: "noopener noreferrer", onclick: () => { pairingSince = Date.now(); setTimeout(loadSpotify, 300); } }, a.url.replace("https://", "")) : null;
    if (pairingSince && Date.now() - pairingSince < 120000) {
      box.replaceChildren(el("p", { class: "hint" }, el("span", { class: "spinner" }), " ", t("spotifyPairing")),
        link ? el("p", { class: "muted small" }, t("spotifyOpenAgain") + ": ", link) : "");
    } else if (a.waiting) {
      pairingSince = 0;
      link.className = "button primary";
      box.replaceChildren(el("p", {}, t("spotifyWait")), el("p", {}, link),
        el("p", {}, t("spotifyCode") + ": ", el("strong", { class: "mono" }, a.code)));
    } else {
      box.replaceChildren(el("p", { class: "muted" }, t("spotifyUnknown")));
    }
  } catch (e) { box.replaceChildren(el("p", { class: "error" }, t("errorPrefix") + e.message)); }
  again();
}

function loadName() {
  const card = $("#name-card"), f = $("#name-form");
  card.hidden = !(state && state.rename);
  if (card.hidden) return;
  if (document.activeElement !== f.name) f.name.value = state.name || "";
  const url = "http://" + (state.name || "boxify") + ".local/";
  $("#name-address").replaceChildren(t("boxNameAddr", { url: "" }), el("a", { href: url }, url));
}
$("#name-form").addEventListener("submit", async ev => {
  ev.preventDefault();
  const f = ev.target, name = f.name.value.trim();
  if (state && name === state.name) return;
  f.querySelector("button").disabled = true;
  try {
    await api("PUT", "/name", { name });
    const url = "http://" + name + ".local/";
    state.name = name; f.name.blur(); loadName();
    $(".brand span").textContent = name; document.title = name;
    toast(t("boxNameDone", { url }));
  } catch (e) {
    toast(e.status === 409 ? t("boxNameTaken") : e.status === 400 ? t("boxNameBad") : e.status === 502 ? t("boxNameNoServer") : t("errorPrefix") + e.message);
  } finally { f.querySelector("button").disabled = false; }
});

async function loadMore() {
  loadName();
  loadWifi();
  loadSpotify();
  loadCompanion();
}

// ------------------------------------------------------------------ companion (optional server)
function clock(iso) {
  const d = new Date(iso);
  return isNaN(d) || d.getFullYear() < 2000 ? "" : d.toLocaleString(LANG === "de" ? "de-DE" : undefined, { dateStyle: "short", timeStyle: "short" });
}
async function loadCompanion() {
  let c;
  try { c = await api("GET", "/companion"); } catch (e) { return; }
  $("#companion-card").hidden = !c.available;
  if (!c.available) return;
  const f = $("#companion-form");
  if (document.activeElement !== f.url) f.url.value = c.url || "";
  f.token.value = "";
  f.token.placeholder = c.token_set ? t("companionTokenSet") : "";
  $("#companion-off").hidden = !c.url && c.off;
  clearTimeout(loadCompanion.timer); // follow the approval live
  if (!c.token_set && !c.off) loadCompanion.timer = setTimeout(loadCompanion, c.url ? 5000 : 15000);
  const st = c.status || {}, box = $("#companion-status");
  const rejected = st.rejected ? el("p", { class: "error" }, t("companionRejected", { u: st.rejected })) : null;
  if (!c.url && c.off) box.replaceChildren(el("p", { class: "muted" }, t("companionOffState")));
  else if (!c.url && st.searching) box.replaceChildren(el("p", { class: "muted" }, t("companionSearch")), rejected);
  else if (!c.url) box.replaceChildren(el("p", { class: "muted" }, t("companionNone")), rejected);
  else if (st.pair_code) box.replaceChildren(el("p", {}, t("companionPair")), el("p", { class: "pair-code" }, st.pair_code),
    st.last_error ? el("p", { class: "error" }, t("companionErr", { e: st.last_error })) : null);
  else if (st.last_error) box.replaceChildren(el("p", { class: "error" }, t("companionErr", { e: st.last_error })));
  else if (clock(st.last_contact)) box.replaceChildren(el("p", {}, t("companionOK", { t: clock(st.last_contact) })),
    clock(st.last_backup) ? el("p", { class: "muted" }, t("companionBackup", { t: clock(st.last_backup) })) : null);
  else box.replaceChildren(el("p", { class: "muted" }, t("companionWait")));
  if (st.sync) box.append(el("p", { class: "muted" }, t("companionSync", { g: st.sync_group || "", t: clock(st.last_sync) || "–" })));
  if (clock(st.restored)) box.append(el("p", { class: "muted" }, t("companionRestored", { t: clock(st.restored) })));
  loadCompanion.url = c.url;
  $("#companion-spotify-row").hidden = !(c.token_set && st.spotify_supported);
  $("#companion-spotify").checked = !!st.keep_spotify;
  $("#companion-spotify-state").textContent = st.keep_spotify && clock(st.spotify_kept) ? t("companionSpotifyKept", { t: clock(st.spotify_kept) }) : "";
}
$("#companion-spotify").addEventListener("change", ev =>
  saveCompanion({ url: loadCompanion.url || "", keep_spotify: ev.target.checked }));
async function saveCompanion(body) {
  try {
    await api("PUT", "/companion", body);
    toast(t("saved"));
    loadCompanion(); setTimeout(loadCompanion, 2500);
  } catch (e) { toast(t("errorPrefix") + e.message); }
}
$("#companion-form").addEventListener("submit", ev => {
  ev.preventDefault();
  const f = ev.target, body = { url: f.url.value.trim() };
  if (f.token.value.trim()) body.token = f.token.value.trim();
  saveCompanion(body);
});
$("#companion-off").addEventListener("click", () => saveCompanion({ url: "", off: true }));
$("#btn-export").addEventListener("click", async ev => {
  if (!pin) return; // plain link works without PIN
  ev.preventDefault();
  const data = await api("GET", "/export");
  const a = el("a", { href: URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: "application/json" })), download: "boxify-export.json" });
  a.click();
});
$("#import-file").addEventListener("change", async ev => {
  const file = ev.target.files[0]; ev.target.value = "";
  if (!file) return;
  try {
    const data = JSON.parse(await file.text());
    const r = await api("POST", "/import", { ...data, replace: false });
    toast(t("importDone", { n: r.imported })); loadCards();
  } catch (e) { toast(t("errorPrefix") + e.message); }
});
$("#phoniebox-file").addEventListener("change", async ev => {
  const file = ev.target.files[0]; ev.target.value = "";
  const box = $("#phoniebox-preview"); box.replaceChildren();
  if (!file) return;
  try {
    const res = await api("POST", "/import/phoniebox", file, true);
    const list = el("ul", { class: "list preview" }, res.cards.map(c =>
      el("li", {}, el("strong", {}, c.kind === "command" ? cmdLabel(c) : c.title), " ", el("span", { class: "muted small mono" }, c.id))));
    const replace = el("input", { type: "checkbox" });
    const withSettings = el("input", { type: "checkbox", checked: true });
    box.append(el("p", {}, t("importPreview", { n: res.cards.length })), list);
    if (res.warnings && res.warnings.length) {
      box.append(el("p", {}, el("strong", {}, t("warnings"))), el("ul", {}, res.warnings.map(w => el("li", { class: "small" }, w))));
    }
    box.append(
      el("label", { class: "check" }, withSettings, " ", t("importSettings")), el("br"),
      el("label", { class: "check" }, replace, " ", t("importReplace")), el("br"),
      el("button", { class: "primary", onclick: async () => {
        try {
          const r = await api("POST", "/import", { cards: res.cards, settings: withSettings.checked ? res.settings : undefined, replace: replace.checked });
          toast(t("importDone", { n: r.imported })); box.replaceChildren(); loadCards();
        } catch (e) { toast(t("errorPrefix") + e.message); }
      } }, t("importApply")));
  } catch (e) { box.append(el("p", { class: "error" }, t("errorPrefix") + e.message)); }
});

// ------------------------------------------------------------------ start
applyI18n();
loadWifi(false).then(() => { if (location.hash === "#wifi" || wifiSetup) showTab("more"); });
loadCards().then(poll);
