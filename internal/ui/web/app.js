const $ = (id) => document.getElementById(id);
const state = {
  games: [], tab: "all", query: "", scanning: false, loaded: false, view: "library",
  display: { view: "grid", cardSize: 170, sort: "name" }, // enregistré dans settings.json
  details: {},     // fiches reçues de Go, par identifiant de jeu
  sheetId: null,   // jeu dont la fiche est ouverte (fenêtre normale)
  consoleId: null, // jeu sélectionné en mode console
  coverPending: new Set(), // jeux dont la jaquette est en cours (téléchargement, recherche)
};
// Réglages venus de Go (goGetPrefs) : effets visuels et lancement.
let prefs = { effects: {}, launch: { minimize: true }, shortcuts: { fullscreen: "F11", fps: "F3", showWindow: "", minimizeWindow: "" } };
const fx = () => prefs.effects || {};
function applyPrefs(p) {
  prefs = { ...prefs, ...p };
  const e = fx();
  document.body.classList.toggle("fx-color", !!e.gameColor);
  document.body.classList.toggle("fx-tilt", !!e.tilt);
  document.body.classList.toggle("fx-motion", !!e.consoleMotion);
  document.body.classList.toggle("fx-depth", !!e.depthOfField);
  document.body.classList.toggle("fx-reflect", !!e.reflection);
  fullscreenTitle();
  if (isConsole()) { for (const s of $("c-track").children) s._key = null; layoutConsole(true); }
}
const FAV_TAB = "\u2605favoris"; // ne peut pas être une étiquette de jeu
const SIZE = { min: 120, max: 480, step: 10, normal: 170 };
const sourceLabel = { steam: "Steam", epic: "Epic", ubisoft: "Ubisoft", battlenet: "Battle.net", windows: "Windows", other: "Autre" };

function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  Object.assign(e, props);
  e.append(...children);
  return e;
}

let toastTimer;
function toast(text, isError) {
  const t = $("toast");
  t.textContent = text;
  t.className = "toast show" + (isError ? " error" : "");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.className = "toast", isError ? 5000 : 2500);
}

// Appelle une fonction Go et affiche son erreur éventuelle.
async function call(name, ...args) {
  try { return await window[name](...args); }
  catch (e) {
    toast(String(e?.message ?? e), true);
    const err = e instanceof Error ? e : new Error(String(e));
    err.fromGo = true; // déjà noté dans le journal, côté Go
    throw err;
  }
}

// ---------- Recherche des jeux ----------

function scan() {
  state.scanning = true;
  $("scanning").hidden = false;
  call("goScan").catch(() => {});
}

// Appelé par Go quand la recherche est terminée.
window.onScanDone = (games) => {
  const first = !state.loaded;
  state.games = games || [];
  state.scanning = false;
  state.loaded = true;
  $("scanning").hidden = true;
  render({ animate: first });
  if (state.view === "settings") renderHiddenGames();
};

// Appelé par Go quand une jaquette vient d'être mise en cache.
let coverTimer;
window.onCover = ({ id, cover }) => {
  const g = state.games.find(g => g.id === id);
  if (!g) return;
  g.cover = cover;
  clearTimeout(coverTimer);
  coverTimer = setTimeout(render, 300); // regrouper les mises à jour
};

// Appelé par Go pendant la passe de jaquettes : jeux dont la jaquette est en
// cours (la liste remplace la précédente), et until : fin de la pause (millisecondes
// Unix, 0 sans pause) quand le Steam Store limite les requêtes. Les cartes déjà
// affichées sont mises à jour sans tout redessiner.
let coverWaitTimer;
window.onCoverPending = ({ ids, until }) => {
  state.coverPending = new Set(ids || []);
  for (const ph of document.querySelectorAll(".placeholder[data-game]"))
    ph.classList.toggle("loading", state.coverPending.has(ph.dataset.game));
  const n = state.coverPending.size, box = $("cover-status");
  const what = n > 1 ? `${n} jaquettes` : "1 jaquette";
  clearInterval(coverWaitTimer);
  const end = until || 0, paused = end > Date.now();
  box.classList.toggle("paused", paused);
  box.hidden = n === 0;
  box.title = "";
  if (!paused) { box.textContent = `${what} en cours…`; return; }
  box.title = "Le Steam Store refuse les recherches trop rapprochées : elles reprennent toutes seules après une pause.";
  const tick = () => {
    const s = Math.max(0, Math.ceil((end - Date.now()) / 1000));
    box.textContent = `Steam limite les recherches : ${what} en attente, reprise dans ${s} s`;
    if (!s) clearInterval(coverWaitTimer);
  };
  tick();
  coverWaitTimer = setInterval(tick, 1000);
};

// ---------- Bibliothèque ----------

function hue(text) {
  let h = 0;
  for (const c of text) h = (h * 31 + c.charCodeAt(0)) % 360;
  return h;
}

// Image de la jaquette, ou carte au nom du jeu si elle manque ou ne se charge pas.
function coverInto(box, game, text) {
  if (game.cover) {
    const img = el("img", { loading: "lazy", alt: "", src: game.cover });
    // Image horizontale (dernier recours) : affichée en entier plutôt que rognée.
    img.onload = () => { if (img.naturalWidth > img.naturalHeight && box.classList.contains("card")) img.className = "wide"; };
    img.onerror = () => {
      call("goCoverFailed", game.id, img.src, false).catch(() => {}); // pour le journal
      placeholder(box, game, text);
    };
    box.append(img);
  } else {
    placeholder(box, game, text);
  }
}

// Fond propre à chaque jeu (déduit de son nom), quand il n'a pas d'image : deux
// taches de lumière placées selon le nom, sur un dégradé.
function gradientOf(game) {
  const h = hue(game.name), n = hue(game.name + "·");
  const x1 = 15 + n % 70, y1 = 8 + (n * 7) % 40, x2 = 10 + (n * 13) % 80;
  return `radial-gradient(circle at ${x1}% ${y1}%, hsl(${h} 70% 58% / .55), transparent 55%), `
    + `radial-gradient(circle at ${x2}% 88%, hsl(${(h + 200) % 360} 60% 45% / .45), transparent 60%), `
    + `linear-gradient(160deg, hsl(${h} 45% 28%), hsl(${(h + 40) % 360} 50% 12%))`;
}

// Carte d'un jeu sans image : initiales en filigrane et nom (ou seulement le texte donné, pour les vignettes).
function placeholder(box, game, text = game.name) {
  box.querySelector("img")?.remove();
  const div = el("div", { className: "placeholder" + (state.coverPending.has(game.id) ? " loading" : "") });
  div.dataset.game = game.id; // mis à jour par onCoverPending
  if (text === game.name) div.append(el("span", { className: "ph-mark", textContent: initials(game.name) }),
    el("span", { className: "ph-name", textContent: game.name }),
    el("span", { className: "ph-wait", textContent: "Recherche de la jaquette" }));
  else div.textContent = text;
  div.style.background = gradientOf(game);
  box.prepend(div);
}

// ---------- Couleur propre à chaque jeu ----------
// Teinte dominante de la jaquette : les pixels colorés et lumineux comptent le plus,
// regroupés par teinte ; la teinte la plus présente donne une couleur vive et lisible.
const colorCache = new Map(); // adresse de la jaquette -> Promise<couleur CSS ou null>
function coverColor(src) {
  if (!colorCache.has(src)) colorCache.set(src, new Promise((resolve) => {
    const img = new Image();
    img.crossOrigin = "anonymous"; // le serveur local des jaquettes l'autorise
    img.onload = () => { try { resolve(dominantColor(img)); } catch { resolve(null); } };
    img.onerror = () => resolve(null);
    img.src = src;
  }));
  return colorCache.get(src);
}
function dominantColor(img) {
  const w = 24, h = 36, canvas = el("canvas", { width: w, height: h });
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  ctx.drawImage(img, 0, 0, w, h);
  const px = ctx.getImageData(0, 0, w, h).data;
  const bins = Array.from({ length: 24 }, () => ({ w: 0, r: 0, g: 0, b: 0 }));
  for (let i = 0; i < px.length; i += 4) {
    const r = px[i], g = px[i + 1], b = px[i + 2];
    const max = Math.max(r, g, b), min = Math.min(r, g, b), d = max - min;
    const sat = max ? d / max : 0, val = max / 255;
    if (sat < .25 || val < .2) continue;
    let hu = max === r ? ((g - b) / d) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
    hu = (hu * 60 + 360) % 360;
    const bin = bins[Math.floor(hu / 15) % 24], weight = sat * sat * val;
    bin.w += weight; bin.r += r * weight; bin.g += g * weight; bin.b += b * weight;
  }
  const best = bins.reduce((a, b) => b.w > a.w ? b : a);
  if (best.w < 3) return null; // image presque grise : couleur d'accent
  const [r, g, b] = [best.r / best.w / 255, best.g / best.w / 255, best.b / best.w / 255];
  const max = Math.max(r, g, b), min = Math.min(r, g, b), d = max - min;
  let hu = max === r ? ((g - b) / d) % 6 : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  hu = Math.round((hu * 60 + 360) % 360);
  const sat = Math.round(Math.min(90, Math.max(55, (d / (1 - Math.abs(max + min - 1) || 1)) * 100)));
  return `hsl(${hu} ${sat}% 60%)`;
}
const setGameColor = (node, c) => c ? node.style.setProperty("--game", c) : node.style.removeProperty("--game");
// Donne sa couleur au jeu partout où il est affiché (cartes, fiche, mode console).
function applyColor(game) {
  if (!fx().gameColor || !game?.cover) return;
  coverColor(game.cover).then((c) => {
    for (const n of document.querySelectorAll("[data-id]")) if (n.dataset.id === game.id) setGameColor(n, c);
    if (state.sheetId === game.id) setGameColor($("sheet"), c);
    if (isConsole() && state.consoleId === game.id) setGameColor($("console"), c);
  });
}

// Initiales pour les vignettes de la liste : « Rocket League » -> « RL ».
function initials(name) {
  const words = name.replace(/[^\p{L}\p{N} ]/gu, " ").split(/\s+/).filter(Boolean);
  return (words.length > 1 ? words[0][0] + words[1][0] : (words[0] || "?").slice(0, 2)).toUpperCase();
}

// Boutons communs aux deux vues.
// Étoile en SVG : parfaitement centrée, quelle que soit la police.
const STAR = '<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true"><path stroke-linejoin="round" stroke-width="2" '
  + 'd="M12 2.8l2.8 5.8 6.3.9-4.6 4.4 1.1 6.3L12 17.2l-5.6 3 1.1-6.3-4.6-4.4 6.3-.9z"/></svg>';
function favButton(game) {
  const b = el("button", {
    className: "fav" + (game.favorite ? " on" : ""),
    innerHTML: STAR,
    title: game.favorite ? "Retirer des favoris" : "Ajouter aux favoris",
  });
  b.onclick = (e) => { e.stopPropagation(); toggleFavorite(game); };
  return b;
}

function actionButtons(game) {
  const play = el("button", { className: "play" }, "▶", el("span", { className: "label", textContent: " Jouer" }));
  const edit = el("button", { className: "icon", textContent: "✎", title: "Modifier" });
  const folder = el("button", { className: "icon", textContent: "📁", title: "Ouvrir le dossier du jeu" });
  play.onclick = (e) => { e.stopPropagation(); launch(game); };
  edit.onclick = (e) => { e.stopPropagation(); openEdit(game); };
  folder.onclick = (e) => { e.stopPropagation(); call("goOpenFolder", game.id).catch(() => {}); };
  folder.hidden = !game.installDir; // jeu Windows dont Windows ne donne pas le dossier
  return [play, edit, folder];
}

// Clic : fiche du jeu (après un court délai, pour laisser passer un double-clic).
// Double-clic ou Entrée : jouer.
function onActivate(node, game) {
  let timer;
  node.onclick = () => { clearTimeout(timer); timer = setTimeout(() => openSheet(game), 230); };
  node.ondblclick = () => { clearTimeout(timer); launch(game); };
  node.onkeydown = (e) => { if (e.key === "Enter" && e.target === node) launch(game); };
}

function makeCard(game) {
  const card = el("div", { className: "card", tabIndex: 0, title: game.name });
  card.dataset.id = game.id;
  card.addEventListener("pointerenter", () => applyColor(game));
  card.addEventListener("focus", () => applyColor(game));
  coverInto(card, game);
  card.append(
    badge(game),
    favButton(game),
    el("div", { className: "overlay" },
      el("div", { className: "name", textContent: game.name }),
      el("div", { className: "actions" }, ...actionButtons(game))));
  onActivate(card, game);
  return card;
}

// Relief : la carte survolée penche vers la souris, un reflet suit le pointeur.
$("grid").addEventListener("pointermove", (e) => {
  if (!fx().tilt || e.pointerType !== "mouse") return;
  const card = e.target.closest(".card");
  if (!card) return;
  const r = card.getBoundingClientRect();
  const x = (e.clientX - r.left) / r.width, y = (e.clientY - r.top) / r.height;
  card.style.setProperty("--rx", ((0.5 - y) * 12).toFixed(2) + "deg");
  card.style.setProperty("--ry", ((x - 0.5) * 14).toFixed(2) + "deg");
  card.style.setProperty("--mx", (x * 100).toFixed(1) + "%");
  card.style.setProperty("--my", (y * 100).toFixed(1) + "%");
});
$("grid").addEventListener("pointerout", (e) => {
  const card = e.target.closest(".card");
  if (!card || card.contains(e.relatedTarget)) return;
  for (const v of ["--rx", "--ry", "--mx", "--my"]) card.style.removeProperty(v);
});

const dateFormat = new Intl.DateTimeFormat("fr-FR", { day: "2-digit", month: "2-digit", year: "numeric" });

function makeRow(game) {
  const thumb = el("div", { className: "thumb" });
  coverInto(thumb, game, initials(game.name));
  const row = el("div", { className: "lrow game", tabIndex: 0, title: game.name },
    thumb,
    el("div", { className: "title" },
      el("div", { className: "name", textContent: game.name }),
      el("div", { className: "dir", textContent: game.installDir || "" })),
    badge(game),
    el("span", { className: "date", textContent: game.installedAt ? dateFormat.format(new Date(game.installedAt * 1000)) : "—" }),
    el("div", { className: "actions" }, favButton(game), ...actionButtons(game)));
  row.dataset.id = game.id;
  onActivate(row, game);
  return row;
}

// En-tête de la liste : un clic sur une colonne trie par cette colonne.
function listHead() {
  const col = (text, sorts) => {
    const span = el("span", { textContent: text });
    if (!sorts) return span;
    const current = sorts.indexOf(state.display.sort);
    span.className = "sortable" + (current >= 0 ? " sorted" : "");
    if (text === "Nom" && current >= 0) span.textContent += state.display.sort === "name" ? " ↑" : " ↓";
    if (text !== "Nom" && current >= 0) span.textContent += " ↓";
    span.onclick = () => setDisplay({ sort: sorts[(current + 1) % sorts.length] });
    return span;
  };
  return el("div", { className: "lrow head" },
    el("span"), col("Nom", ["name", "name-desc"]), col("Launcher", ["source"]),
    col("Installé le", ["installed"]), el("span"));
}

// Étiquette : nom du launcher, ou du dossier configuré pour les autres jeux
// (couleur stable déduite du nom).
function badge(game) {
  const b = el("span", { className: "badge " + game.source, textContent: game.label || game.source });
  if (game.source === "other") b.style.color = `hsl(${hue(game.label || "")} 70% 75%)`;
  return b;
}

// Un onglet par étiquette présente parmi les jeux affichés : un launcher
// désactivé (ou sans jeu) n'a pas d'onglet.
const storeOrder = ["steam", "epic", "ubisoft", "battlenet", "windows"];
function renderTabs(visible, target = $("tabs")) {
  const stores = storeOrder.map(src => visible.find(g => g.source === src)?.label).filter(Boolean);
  const others = [...new Set(visible.filter(g => g.source === "other").map(g => g.label))]
    .sort((a, b) => a.localeCompare(b, "fr", { sensitivity: "base" }));
  const tabs = ["all", ...(visible.some(g => g.favorite) ? [FAV_TAB] : []), ...new Set([...stores, ...others])];
  if (!tabs.includes(state.tab)) state.tab = "all";
  target.replaceChildren(...tabs.map(t => el("button", {
    className: "ghost" + (t === state.tab ? " active" : ""),
    textContent: t === "all" ? "Tous" : t === FAV_TAB ? "★ Favoris" : t,
    onclick: () => { state.tab = t; render({ animate: true }); },
  })));
}

// Tri choisi, les favoris toujours en tête.
const collator = new Intl.Collator("fr", { sensitivity: "base", numeric: true });
const storeRank = (g) => { const i = storeOrder.indexOf(g.source); return i < 0 ? storeOrder.length : i; };
const sorts = {
  "name": (a, b) => collator.compare(a.name, b.name),
  "name-desc": (a, b) => collator.compare(b.name, a.name),
  "source": (a, b) => storeRank(a) - storeRank(b) || collator.compare(a.label || "", b.label || "") || collator.compare(a.name, b.name),
  "installed": (a, b) => (b.installedAt || 0) - (a.installedAt || 0) || collator.compare(a.name, b.name),
  "played": (a, b) => (b.lastPlayed || 0) - (a.lastPlayed || 0) || collator.compare(a.name, b.name),
};
function sortGames(list) {
  const by = sorts[state.display.sort] || sorts.name;
  return list.sort((a, b) => (b.favorite - a.favorite) || by(a, b));
}

// Cascade : un léger décalage par carte, plafonné pour qu'une grande bibliothèque n'attende pas.
function cascade(nodes) {
  if (!fx().cascade) return;
  nodes.forEach((n, i) => { n.classList.add("enter"); n.style.setProperty("--d", Math.min(i, 30) * 28 + "ms"); });
}

// ---------- Récemment lancés ----------
const relFormat = new Intl.RelativeTimeFormat("fr", { numeric: "auto" });
function playedText(t) {
  const s = Date.now() / 1000 - t;
  if (s < 60) return "à l'instant";
  if (s < 3600) return relFormat.format(-Math.floor(s / 60), "minute");
  if (s < 86400) return relFormat.format(-Math.floor(s / 3600), "hour");
  if (s < 30 * 86400) return relFormat.format(-Math.floor(s / 86400), "day");
  return "le " + dateFormat.format(new Date(t * 1000));
}

let recentShown = [];
// Autant de cartes que la largeur en permet sur une ligne (2 à 6).
const recentCount = () => Math.max(2, Math.min(6, Math.floor(($("library-view").clientWidth - 48 + 20) / 320)));
function renderRecent(animate) {
  const show = fx().recent && state.loaded && state.view === "library" && state.display.view === "grid"
    && state.tab === "all" && !state.query.trim();
  const n = recentCount();
  recentShown = show ? state.games.filter(g => !g.hidden && g.lastPlayed)
    .sort((a, b) => b.lastPlayed - a.lastPlayed).slice(0, n) : [];
  $("recent").hidden = !recentShown.length;
  $("recent-row").style.setProperty("--n", n);
  $("recent-row").replaceChildren(...recentShown.map(makeRecent));
  if (animate) cascade([...$("recent-row").children]);
}
new ResizeObserver(() => {
  if (!$("recent").hidden && recentCount() !== Number($("recent-row").style.getPropertyValue("--n"))) renderRecent();
}).observe($("library-view"));

// Grande carte : image de la fiche (ou jaquette floutée), logo ou nom, date du lancement.
function makeRecent(game) {
  needDetails(game);
  applyColor(game);
  const d = state.details[game.id];
  const card = el("div", { className: "rcard", tabIndex: 0, title: game.name });
  card.dataset.id = game.id;
  const src = d?.hero || game.cover;
  const bg = el("div", { className: "r-bg" + (d?.hero ? "" : " blur") });
  if (src) bg.style.backgroundImage = `url("${src}")`;
  else bg.style.background = gradientOf(game);
  let title = el("div", { className: "r-name", textContent: game.name });
  if (d?.logo) {
    const logo = el("img", { className: "r-logo", src: d.logo, alt: game.name });
    logo.onerror = () => logo.replaceWith(title);
    title = logo;
  }
  const play = el("button", { className: "play" }, "▶", el("span", { className: "label", textContent: " Jouer" }));
  play.onclick = (e) => { e.stopPropagation(); launch(game); };
  card.append(bg, el("div", { className: "r-info" }, title,
    el("div", { className: "r-when", textContent: "Lancé " + playedText(game.lastPlayed) })), play);
  onActivate(card, game);
  return card;
}

let shownGames = [];
// animate : apparition en cascade (chargement, changement d'onglet).
function render({ animate = false } = {}) {
  if (state.sheetId) renderSheet();
  if (isConsole()) return renderConsole(animate);
  renderRecent(animate);
  const q = state.query.trim().toLowerCase();
  const visible = state.games.filter(g => !g.hidden);
  if (state.loaded) renderTabs(visible);
  const list = sortGames(visible.filter(g =>
    (state.tab === "all" || (state.tab === FAV_TAB ? g.favorite : g.label === state.tab)) &&
    (!q || g.name.toLowerCase().includes(q))));

  shownGames = list;
  const container = $("grid");
  if (state.display.view === "list") {
    container.className = "list";
    container.replaceChildren(...(list.length ? [listHead(), ...list.map(makeRow)] : []));
  } else {
    container.className = "grid";
    container.replaceChildren(...list.map(makeCard));
  }
  if (animate) cascade([...container.querySelectorAll(".card, .lrow.game")]);
  $("count").textContent = state.view === "library" && state.loaded
    ? `${list.length} jeu${list.length > 1 ? "x" : ""}` : "";

  const msg = $("message");
  msg.replaceChildren();
  if (!state.loaded) {
    msg.textContent = "Recherche des jeux installés…";
  } else if (visible.length === 0) {
    const btn = el("button", { className: "btn", textContent: "Configurer les dossiers" });
    btn.onclick = () => showView("settings");
    msg.append("Aucun jeu trouvé.", el("br"), btn);
  } else if (list.length === 0) {
    msg.textContent = "Aucun jeu ne correspond.";
  }
  msg.hidden = msg.childNodes.length === 0;
}

async function toggleFavorite(game) {
  const favorite = !game.favorite;
  try {
    await call("goSetFavorite", game.id, favorite);
    game.favorite = favorite;
    render();
  } catch {}
}

// ---------- Présentation : vue, taille, tri ----------

function applyDisplay() {
  const d = state.display;
  $("grid").style.setProperty("--card-w", d.cardSize + "px");
  $("card-size").value = d.cardSize;
  $("sort").value = d.sort;
  $("size-tool").hidden = d.view !== "grid";
  for (const b of $("view-switch").children) b.classList.toggle("active", b.dataset.view === d.view);
}

let displayTimer;
// change : { view?, cardSize?, sort? }. La taille n'a pas besoin de redessiner les jeux.
function setDisplay(change) {
  const before = state.display;
  state.display = { ...before, ...change };
  state.display.cardSize = Math.min(SIZE.max, Math.max(SIZE.min, state.display.cardSize));
  applyDisplay();
  if (state.display.view !== before.view || state.display.sort !== before.sort) render();
  clearTimeout(displayTimer);
  displayTimer = setTimeout(() => call("goSaveDisplay", state.display).catch(() => {}), 400);
}

// L'en-tête de la liste se colle sous la barre d'outils, qui peut passer sur deux lignes.
new ResizeObserver(() => document.body.style.setProperty("--toolbar-h", $("toolbar").offsetHeight + "px")).observe($("toolbar"));

$("sort").onchange = (e) => setDisplay({ sort: e.target.value });
$("card-size").oninput = (e) => setDisplay({ cardSize: Number(e.target.value) });
for (const b of $("view-switch").children) b.onclick = () => setDisplay({ view: b.dataset.view });

// Ctrl + molette, Ctrl + / Ctrl - / Ctrl 0 : taille des jaquettes (au lieu du zoom de la page).
const canResize = () => state.view === "library" && state.display.view === "grid" && !$("edit-dialog").open;
document.addEventListener("wheel", (e) => {
  if (!e.ctrlKey) return;
  e.preventDefault();
  if (canResize()) setDisplay({ cardSize: state.display.cardSize + (e.deltaY < 0 ? SIZE.step : -SIZE.step) });
}, { passive: false });

// ---------- Fiche d'un jeu ----------

// Demande la fiche à Go (une fois) ; elle arrive dans onDetails.
const detailsAsked = new Set();
function needDetails(game) {
  if (!game || detailsAsked.has(game.id)) return;
  detailsAsked.add(game.id);
  call("goGameDetails", game.id).catch(() => detailsAsked.delete(game.id));
}
window.onDetails = ({ id, details }) => {
  state.details[id] = details;
  if (state.sheetId === id) renderSheet();
  if (isConsole() && state.consoleId === id) renderConsoleInfo();
  // Carte « Récemment lancés » : remplacée seule, en gardant la sélection à la manette.
  const old = [...$("recent-row").children].find(n => n.dataset.id === id);
  const game = state.games.find(g => g.id === id);
  if (old && game) {
    const fresh = makeRecent(game), had = document.activeElement === old;
    old.replaceWith(fresh);
    if (had) fresh.focus({ preventScroll: true });
  }
};

const sizeText = (b) => b >= 1e9 ? (b / 1e9).toLocaleString("fr-FR", { maximumFractionDigits: 1 }) + " Go"
  : (b / 1e6).toLocaleString("fr-FR", { maximumFractionDigits: 0 }) + " Mo";

// Bloc commun à la fiche et au mode console : titre ou logo, textes, boutons, infos locales.
function infoBlock(game) {
  const d = state.details[game.id];
  const title = el("h2", { textContent: game.name });
  let head = title;
  if (!d?.logo && d?.icon) {
    const icon = el("img", { className: "app-icon", src: d.icon, alt: "" });
    icon.onerror = () => icon.remove();
    head = el("div", { className: "titled" }, icon, title);
  }
  if (d?.logo) {
    head = el("img", { className: "logo", src: d.logo, alt: game.name, title: game.name });
    head.onerror = () => head.replaceWith(title);
  }
  const meta = [d?.genres?.join(", "), d?.developers?.join(", "), d?.released].filter(Boolean).join("  ·  ");
  const desc = d
    ? el("p", { className: "desc" + (d.description ? "" : " muted"),
        textContent: d.description || "Pas de description trouvée pour ce jeu." })
    : el("p", { className: "desc muted", textContent: "Chargement de la fiche…" });

  const [play, edit, folder] = actionButtons(game);
  const facts = [
    badge(game),
    el("span", { textContent: game.exe ? "Lancé par son exe" : `Lancé par ${sourceLabel[game.source] || game.source}` }),
  ];
  if (game.installedAt) facts.push(el("span", { textContent: "Installé le " + dateFormat.format(new Date(game.installedAt * 1000)) }));
  if (d && d.sizeBytes > 0) facts.push(el("span", { textContent: sizeText(d.sizeBytes) }));
  else if (d && d.sizeBytes < 0) facts.push(el("span", { textContent: "Taille : calcul…" }));
  facts.push(el("span", { className: "path", textContent: game.exe || game.installDir || game.appId || "" }));

  return el("div", { className: "info" },
    head,
    meta ? el("div", { className: "meta", textContent: meta }) : "",
    desc,
    el("div", { className: "actions" }, play, favButton(game), edit, folder),
    el("div", { className: "facts" }, ...facts));
}

function openSheet(game) {
  state.sheetId = game.id;
  setGameColor($("sheet"), null);
  applyColor(game);
  needDetails(game);
  renderSheet();
  $("sheet").hidden = false;
  $("sheet").scrollTop = 0;
  padHelp();
}

function closeSheet() {
  if (!state.sheetId) return;
  const id = state.sheetId;
  state.sheetId = null;
  $("sheet").hidden = true;
  padHelp();
  if (document.body.classList.contains("pad")) focusItem(itemFor(id));
}

function renderSheet() {
  const game = state.games.find(g => g.id === state.sheetId);
  if (!game) return closeSheet();
  const d = state.details[game.id];
  const hadFocus = $("sheet").contains(document.activeElement);

  const bgSrc = d?.hero || game.cover;
  const bg = el("div", { className: "sheet-bg" + (d?.hero ? "" : " blur") });
  if (bgSrc) bg.append(el("img", { src: bgSrc, alt: "" }));
  else bg.style.background = gradientOf(game);
  const cover = el("div", { className: "sheet-cover" });
  coverInto(cover, game);
  const close = el("button", { className: "sheet-close", textContent: "✕", title: "Fermer (Échap)" });
  close.onclick = closeSheet;

  $("sheet").replaceChildren(bg, el("div", { className: "sheet-glow" }), close,
    el("div", { className: "sheet-body" }, cover, infoBlock(game)));
  if (hadFocus || document.body.classList.contains("pad")) $("sheet").querySelector(".play")?.focus({ preventScroll: true });
}

// ---------- Mode console (plein écran) ----------

const isConsole = () => document.body.classList.contains("console");
let consoleList = [];

function renderConsole(animate) {
  const visible = state.games.filter(g => !g.hidden);
  if (state.loaded) renderTabs(visible, $("c-tabs"));
  consoleList = sortGames(visible.filter(g =>
    state.tab === "all" || (state.tab === FAV_TAB ? g.favorite : g.label === state.tab)));

  $("c-empty").hidden = consoleList.length > 0;
  $("c-empty").textContent = state.loaded ? "Aucun jeu dans cet onglet." : "Recherche des jeux installés…";
  $("c-track").replaceChildren(...consoleList.map((g, i) => {
    const tile = el("div", { className: "tile", title: g.name });
    coverInto(tile, g, g.name);
    if (g.cover) { // profondeur de champ : copie floutée, affichée en fondu
      const dof = el("img", { className: "dof", alt: "", src: g.cover, loading: "lazy" });
      dof.onerror = () => dof.remove();
      tile.append(dof);
    }
    if (g.favorite) tile.append(el("span", { className: "star", innerHTML: STAR }));
    tile.onclick = () => selectConsole(i);
    tile.ondblclick = () => launch(g);
    const mirror = el("i");
    mirror.style.background = g.cover ? `center / cover url("${g.cover}")` : gradientOf(g);
    const slot = el("div", { className: "slot" }, tile, el("div", { className: "refl" }, mirror));
    slot.dataset.id = g.id;
    return slot;
  }));
  let i = consoleList.findIndex(g => g.id === state.consoleId);
  selectConsole(i < 0 ? 0 : i, true);
  if (animate) cascade([...$("c-track").querySelectorAll(".tile")]);
}

// Place les jeux de la bande autour du jeu sélectionné, selon la forme choisie et les effets.
// Seuls les jeux dont la place change sont modifiés ; au-delà de 24 jeux de distance, rien
// ne bouge plus (ils sont hors de l'écran).
const WAVE = [1, .45, .16, .05];      // hauteur de la vague selon la distance à la sélection
const DIM = [0, .22, .42, .58];        // voile sombre (profondeur de champ)
const BLUR = [0, .6, 1];               // part de la copie floutée
function layoutConsole(instant) {
  const track = $("c-track"), slots = track.children;
  const i = consoleList.findIndex(g => g.id === state.consoleId);
  if (i < 0 || !slots[i]) return;
  const e = fx(), shape = e.consoleShape || "flat";
  const wave = !!e.wave && shape !== "carousel", depth = !!e.depthOfField, reflect = !!e.reflection;
  track.classList.toggle("wave", wave);
  track.classList.toggle("inertia", !!e.inertia);
  track.classList.toggle("mblur", !!e.inertia && !!e.motionBlur);
  if (instant) track.classList.add("still");
  const w = slots[i].offsetWidth, h = slots[i].offsetHeight;
  const step = slots.length > 1 ? slots[1].offsetLeft - slots[0].offsetLeft : w;
  track.style.transform = `translate3d(${($("c-strip").clientWidth / 2 - slots[i].offsetLeft - w / 2).toFixed(1)}px, 0, 0)`;
  const R = 14 * step; // rayon de l'arc
  // Au-delà de « reach » jeux de la sélection, un jeu est hors de l'écran : il n'est pas
  // dessiné. Avec des centaines de jeux, chacun avec sa jaquette, sa copie floutée et son
  // reflet, la carte graphique finissait par saturer (écran qui clignote puis noir).
  const half = $("c-strip").clientWidth / 2 + w * (1 + (e.scale ?? 20) / 100);
  const reach = 2 + Math.ceil(shape === "carousel" ? Math.max(0, half - 0.78 * w) / (0.3 * w) : half / step);
  const grow = (e.scale ?? 20) / 100, ratio = (e.neighborScale ?? 45) / 100, L = (e.lift ?? 24) / 100 * h;
  // Sol des reflets : juste sous le plus bas des jeux non sélectionnés (le jeu sélectionné, lui,
  // se pose sur son propre reflet). Plus bas, les reflets sortiraient de l'écran.
  let low = 0;
  for (let k = 1; k <= 4; k++) low = Math.max(low, grow * ratio ** k * h / 2 - (wave ? WAVE[k] ?? 0 : 0) * L);
  const floor = low + 4;
  for (let k = 0; k < slots.length; k++) {
    const slot = slots[k], tile = slot.firstChild, refl = slot.lastChild;
    const d = Math.max(-24, Math.min(24, k - i)), ad = Math.abs(d), sg = Math.sign(d);
    // Place de l'emplacement (forme de la bande), par rapport à sa place dans une bande plate.
    let geo = "none";
    if (shape === "arc") {
      const a = Math.max(-1.05, Math.min(1.05, d * step / R));
      geo = `translate(${(R * Math.sin(a) - d * step).toFixed(1)}px, ${(R * (1 - Math.cos(a))).toFixed(1)}px) rotate(${(a * 180 / Math.PI).toFixed(2)}deg)`;
    } else if (shape === "carousel") {
      const x = d ? sg * (0.78 * w + (ad - 1) * 0.3 * w) - d * step : 0;
      geo = `perspective(${Math.round(4 * w)}px) translate3d(${x.toFixed(1)}px, 0, ${(d ? -0.6 * w : 0.12 * w).toFixed(1)}px) rotateY(${d ? -sg * 55 : 0}deg)`;
    }
    // Jaquette : vague, ou seulement le jeu sélectionné en avant, soulevé de « Surélévation ».
    const wv = wave ? (WAVE[ad] ?? 0) : (d ? 0 : 1);
    const scale = 1 + grow * (d ? ratio ** ad : 1);
    const lift = wv * L;
    const tileT = `translateY(${(-lift).toFixed(1)}px) scale(${scale.toFixed(3)})`;
    // Reflet : le jeu sélectionné se pose toujours sur le sien (il monte avec lui) ; les autres
    // flottent au-dessus du sol, leur reflet en est le symétrique.
    const bottom = (scale - 1) * h / 2 - lift;
    const reflY = d === 0 ? bottom + 4 : 2 * floor - bottom;
    const reflT = `translateY(${reflY.toFixed(1)}px) scale(${scale.toFixed(3)})`;
    const far = Math.abs(k - i) > reach;
    const key = `${geo}|${tileT}|${reflect}|${depth ? Math.min(ad, 3) : -1}|${ad}|${far}`;
    if (slot._key === key) continue;
    slot._key = key;
    slot.classList.toggle("far", far);
    slot.style.transform = geo;
    slot.style.zIndex = Math.max(0, 30 - ad);
    tile.style.transform = tileT;
    tile.style.setProperty("--delay", Math.min(ad, 5) * 35 + "ms");
    tile.style.setProperty("--dim", depth ? DIM[Math.min(ad, 3)] : 0);
    tile.classList.toggle("sel", d === 0);
    const dof = tile.querySelector(".dof");
    if (dof) dof.style.opacity = depth ? BLUR[Math.min(ad, 2)] : 0;
    if (reflect) refl.style.transform = reflT;
  }
  if (instant) { void track.offsetWidth; track.classList.remove("still"); }
}
new ResizeObserver(() => { if (isConsole()) { for (const s of $("c-track").children) s._key = null; layoutConsole(true); } })
  .observe($("c-strip"));

// Sélectionne le jeu n° i de la bande : fond, fiche et position de la bande.
let bgTimer, fastTimer, infoTimer, lastMove = 0;
function selectConsole(i, instant) {
  if (!consoleList.length) {
    state.consoleId = null;
    $("c-info").replaceChildren();
    setConsoleBackground("", false);
    return;
  }
  i = Math.max(0, Math.min(consoleList.length - 1, i));
  const game = consoleList[i];
  const prev = consoleList.findIndex(g => g.id === state.consoleId);
  const dir = instant || prev < 0 ? 0 : Math.sign(i - prev);
  state.consoleId = game.id;
  // Déplacements rapprochés (touche ou stick maintenus) : la bande suit sans traîner, avec le
  // flou de mouvement s'il est activé.
  let fast = false;
  if (!instant) {
    const now = performance.now(), track = $("c-track");
    fast = now - lastMove < 170;
    lastMove = now;
    clearTimeout(fastTimer);
    track.classList.toggle("fast", fast);
    if (fast) fastTimer = setTimeout(() => track.classList.remove("fast"), 220);
  }
  // La bande glisse (transform), elle ne défile jamais : rien au-dessus ne peut se décaler.
  layoutConsole(instant);
  // Fond plein écran, fiche et couleur du jeu : chaque changement charge une grande image et
  // redessine tout l'écran. En défilement rapide, on attend que la sélection s'arrête.
  clearTimeout(infoTimer);
  const showInfo = () => {
    if (!game.cover) setGameColor($("console"), null);
    applyColor(game);
    renderConsoleInfo(dir);
  };
  if (fast) infoTimer = setTimeout(showInfo, 180);
  else showInfo();
  // Fiche demandée après un court arrêt, pour ne pas tout charger en faisant défiler.
  clearTimeout(bgTimer);
  bgTimer = setTimeout(() => needDetails(game), instant ? 0 : 250);
}

function consoleGame() { return consoleList.find(g => g.id === state.consoleId) || null; }

// dir : sens du déplacement (-1, 1), 0 pour une simple mise à jour de la fiche.
function renderConsoleInfo(dir = 0) {
  const game = consoleGame();
  if (!game) return;
  if (!fx().directionalBg) dir = 0;
  const info = $("c-info");
  const hadFocus = info.contains(document.activeElement);
  const d = state.details[game.id];
  info.replaceChildren(infoBlock(game));
  info.style.setProperty("--from", dir * 48 + "px");
  info.classList.toggle("slide", dir !== 0);
  const src = d?.hero || game.cover;
  setConsoleBackground(src ? `url("${src}")` : gradientOf(game), !d?.hero && !!src, dir);
  if (hadFocus) $("c-info").querySelector(".play")?.focus({ preventScroll: true });
}

// Fond en fondu : deux calques, l'un apparaît pendant que l'autre disparaît.
let bgLayer = 0, bgCurrent = null;
// image : valeur CSS (url(...) ou dégradé), vide pour un fond noir.
// dir : le nouveau fond arrive de ce côté (fond qui suit la direction), 0 : fondu sur place.
function setConsoleBackground(image, blur, dir = 0) {
  const key = image + "|" + blur;
  if (key === bgCurrent) return;
  bgCurrent = key;
  const layers = document.querySelectorAll(".c-bg .layer");
  bgLayer = 1 - bgLayer;
  const next = layers[bgLayer], prev = layers[1 - bgLayer];
  next.style.backgroundImage = image || "none";
  next.classList.toggle("blur", blur);
  next.style.animation = "none"; // fond animé : la nouvelle image repart du début
  next.style.transition = "none";
  next.style.translate = `${dir * 4}% 0`;
  void next.offsetWidth;
  next.style.animation = next.style.transition = "";
  next.style.translate = "0 0";
  if (dir) prev.style.translate = `${-dir * 4}% 0`;
  next.classList.add("on");
  prev.classList.remove("on");
}

// Molette : jeu précédent / suivant.
let wheelAt = 0;
$("console").addEventListener("wheel", (e) => {
  if (e.ctrlKey || $("edit-dialog").open) return;
  e.preventDefault();
  const now = Date.now();
  if (now - wheelAt < 120) return;
  wheelAt = now;
  queueConsoleSelect((e.deltaY || e.deltaX) > 0 ? 1 : -1);
}, { passive: false });

// Flèches et Entrée en mode console. Haut : boutons de la fiche ; bas : retour à la bande.
function consoleMove(dx, dy) {
  const inInfo = $("c-info").contains(document.activeElement);
  if (dy < 0 && !inInfo) return $("c-info").querySelector(".play")?.focus();
  if (dy > 0 && inInfo) return document.activeElement.blur();
  if (!dx) return;
  if (inInfo) return moveInOrder($("c-info").querySelector(".actions"), dx);
  queueConsoleSelect(dx);
}

// Au plus un déplacement de la bande par image affichée : des appuis plus rapprochés (touche
// maintenue, appuis en rafale) s'additionnent au lieu de s'empiler, et rien n'est rattrapé
// après coup.
let consoleTarget = null;
function queueConsoleSelect(step) {
  const from = consoleTarget ?? consoleList.findIndex(g => g.id === state.consoleId);
  const first = consoleTarget === null;
  consoleTarget = Math.max(0, Math.min(consoleList.length - 1, from + step));
  if (first) requestAnimationFrame(() => {
    const target = consoleTarget;
    consoleTarget = null;
    if (isConsole()) selectConsole(target);
  });
}

function updateClock() {
  $("c-clock").textContent = new Date().toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit" });
}
updateClock();
setInterval(updateClock, 15000);

// ---------- Fenêtre (sans barre de titre Windows) ----------

const win = (action) => call("goWindow", action).catch(() => {});
$("win-min").onclick = () => win("minimize");
$("win-max").onclick = () => win("maximize");
$("win-close").onclick = () => win("close");

// Appelé par Go quand la fenêtre est agrandie ou restaurée.
window.onWindowState = ({ maximized, minimized }) => {
  state.minimized = !!minimized;
  document.body.classList.toggle("minimized", state.minimized);
  if (minimized) return;
  pad.held = {}; // boutons gardés enfoncés pendant la partie : pas d'action au retour
  startPad();
  document.body.classList.toggle("maximized", maximized);
  $("win-max").innerHTML = maximized ? "&#xE923;" : "&#xE922;";
  $("win-max").title = maximized ? "Restaurer" : "Agrandir";
};

// L'en-tête sert de barre de titre : glisser pour déplacer, double-clic pour agrandir.
let headerDown = 0;
document.querySelector("header").addEventListener("mousedown", (e) => {
  if (e.button !== 0 || e.target.closest("button, input, select, a")) return;
  const now = Date.now();
  if (now - headerDown < 400) { headerDown = 0; win("maximize"); return; }
  headerDown = now;
  win("drag");
});
for (const edge of document.querySelectorAll("[data-resize]")) {
  edge.addEventListener("mousedown", (e) => {
    if (e.button === 0) { e.preventDefault(); win("resize-" + edge.dataset.resize); }
  });
}

// La fiche s'ouvre sous l'en-tête, qui garde ses boutons.
new ResizeObserver(() => document.body.style.setProperty("--header-h", document.querySelector("header").offsetHeight + "px"))
  .observe(document.querySelector("header"));

// ---------- Plein écran ----------

function fullscreenTitle() {
  const key = prefs.shortcuts?.fullscreen;
  $("fullscreen-btn").title = state.display.fullscreen
    ? `Quitter le plein écran (${key ? key + " ou " : ""}Échap)` : "Plein écran" + (key ? ` (${key})` : "");
}
async function setFullscreen(on) {
  const now = await call("goSetFullscreen", on).catch(() => state.display.fullscreen);
  $("fullscreen-btn").classList.toggle("active", now);
  if (now !== state.display.fullscreen) setDisplay({ fullscreen: now });
  state.display.fullscreen = now;
  fullscreenTitle();
  if (now) {
    // On entre en mode console sur le jeu sélectionné (fiche ouverte ou jeu choisi à la manette).
    const g = state.games.find(g => g.id === state.sheetId) || focusedGame();
    if (g) state.consoleId = g.id;
    closeSheet();
  }
  document.body.classList.toggle("console", now);
  render({ animate: now });
  padHelp();
}
const toggleFullscreen = () => setFullscreen(!state.display.fullscreen);
$("fullscreen-btn").onclick = toggleFullscreen;

// Lancement : animation (jaquette et titre en grand sur l'image du jeu) pendant que le jeu
// démarre, puis la fenêtre se réduit si le réglage « Lancement » le demande.
let launching = false;
async function launch(game) {
  if (launching) return;
  launching = true;
  const anim = fx().launchAnimation;
  const shown = anim ? showLaunching(game) : null;
  if (!anim) toast(`Lancement de ${game.name}…`);
  try {
    await call("goLaunch", game.id);
  } catch {
    hideLaunching(false);
    launching = false;
    return;
  }
  game.lastPlayed = Math.floor(Date.now() / 1000);
  if (shown) await shown;
  const minimize = prefs.launch?.minimize;
  if (minimize) win("minimize");
  // Fenêtre réduite : on retire l'animation sans fondu, elle ne doit pas réapparaître au retour.
  setTimeout(() => {
    hideLaunching(!minimize);
    launching = false;
    if (state.display.sort === "played") render(); else if (!isConsole()) renderRecent();
  }, minimize ? 250 : 0);
}

function showLaunching(game) {
  const d = state.details[game.id];
  const box = $("launching");
  const src = d?.hero || game.cover;
  const bg = el("div", { className: "l-bg" + (d?.hero ? "" : " blur") });
  if (src) bg.style.backgroundImage = `url("${src}")`;
  else bg.style.background = gradientOf(game);
  const cover = el("div", { className: "l-cover" });
  coverInto(cover, game);
  let title = el("div", { className: "l-title", textContent: game.name });
  if (d?.logo) {
    const logo = el("img", { className: "l-logo", src: d.logo, alt: game.name });
    logo.onerror = () => logo.replaceWith(title);
    title = logo;
  }
  box.replaceChildren(bg, el("div", { className: "l-content" }, cover,
    el("div", { className: "l-text" }, title, el("div", { className: "l-status", textContent: "Lancement…" }),
      el("div", { className: "l-bar" }, el("i")))));
  setGameColor(box, null);
  if (fx().gameColor && game.cover) coverColor(game.cover).then(c => { if (!box.hidden) setGameColor(box, c); });
  box.className = "launching";
  box.hidden = false;
  return new Promise(r => setTimeout(r, 1300));
}

function hideLaunching(fade) {
  const box = $("launching");
  if (box.hidden) return;
  const done = () => { box.hidden = true; box.replaceChildren(); };
  if (!fade) return done();
  box.classList.add("out");
  setTimeout(done, 300);
}

// ---------- Modifier un jeu ----------

let editing = null;

async function openEdit(game) {
  editing = game;
  $("edit-title").textContent = game.name;
  $("edit-name").value = game.name === game.defaultName ? "" : game.name;
  $("edit-name").placeholder = game.defaultName;

  const direct = !!game.exe; // vide = lancé par Steam ou Epic
  $("edit-exe-block").hidden = !direct;
  $("edit-launch").textContent = direct ? ""
    : game.source === "windows" ? `Lancé par Windows : explorer.exe ${"shell:AppsFolder\\" + game.appId}`
    : `Lancé par le launcher ${sourceLabel[game.source]}.`;

  if (direct) {
    const choice = await call("goExeCandidates", game.id).catch(() => null);
    const sel = $("edit-exe");
    sel.replaceChildren(el("option", { value: "", textContent: "Automatique" }));
    for (const c of choice?.candidates ?? []) {
      const mb = (c.size / 1048576).toFixed(c.size < 10485760 ? 1 : 0);
      sel.append(el("option", { value: c.rel, textContent: `${c.rel}  (${mb} Mo)` }));
    }
    sel.value = choice?.custom ?? "";
    $("edit-current").textContent = "Lancé actuellement : " + (choice?.current || game.exe);
  }
  $("edit-dialog").showModal();
  $("edit-name").focus();
  padHelp();
}

$("edit-cancel").onclick = () => $("edit-dialog").close();
$("edit-dialog").addEventListener("close", () => {
  padHelp();
  if (document.body.classList.contains("pad") && !isConsole() && !state.sheetId) focusItem(itemFor(editing?.id));
});
$("edit-save").onclick = async () => {
  const exe = $("edit-exe-block").hidden ? "" : $("edit-exe").value;
  try {
    await call("goEditGame", editing.id, $("edit-name").value, exe);
    $("edit-dialog").close();
    toast("Modifications enregistrées.");
    scan();
  } catch {}
};
$("edit-hide").onclick = async () => {
  try {
    await call("goSetHidden", editing.id, true);
    $("edit-dialog").close();
    toast(`${editing.name} est masqué. Tu peux le réafficher dans les paramètres.`);
    scan();
  } catch {}
};
$("edit-name").onkeydown = (e) => { if (e.key === "Enter") $("edit-save").click(); };

// ---------- Paramètres ----------

// Liste de dossiers modifiable : une ligne par dossier, plus « Parcourir » et « Saisir ».
// Sans opts.browse, une simple liste de valeurs à saisir (AppId des jeux Windows).
function folderList(container, values, opts = { browse: true }) {
  const rows = el("div");
  const addRow = (value = "") => {
    const input = el("input", { type: "text", value, spellcheck: false, placeholder: opts.placeholder || "Chemin du dossier" });
    const remove = el("button", { className: "btn", textContent: "✕", title: "Retirer" });
    const row = el("div", { className: "row" }, input, remove);
    remove.onclick = () => { row.remove(); refreshSettings(); };
    rows.append(row);
    return input;
  };
  values.forEach(v => addRow(v));

  const browse = el("button", { className: "btn", textContent: "＋ Ajouter un dossier…" });
  const type = el("button", { className: "btn", textContent: "＋ Saisir un chemin" });
  browse.onclick = async () => {
    const path = await call("goPickFolder", "").catch(() => "");
    if (path) { addRow(path); refreshSettings(); }
  };
  type.onclick = () => { addRow().focus(); refreshSettings(); };
  if (opts.addLabel) type.textContent = opts.addLabel;
  container.replaceChildren(rows, el("div", { className: "list-actions" }, ...(opts.browse ? [browse] : []), type));
  return () => [...rows.querySelectorAll("input")].map(i => i.value.trim()).filter(Boolean);
}

let readSettings = null;

// Réglages simples : case de la page ↔ chemin dans settings.json. Sert au chargement, à
// l'enregistrement et au bouton « Par défaut » (valeurs par défaut données par Go).
const FIELDS = {
  "steam-enabled": "steam.enabled", "steam-path": "steam.path",
  "epic-enabled": "epic.enabled", "epic-data": "epic.dataDir",
  "ubisoft-enabled": "ubisoft.enabled", "ubisoft-registry": "ubisoft.registry",
  "battlenet-enabled": "battlenet.enabled", "battlenet-registry": "battlenet.registry",
  "windows-enabled": "windows.enabled",
  "launch-minimize": "launch.minimize",
  "sys-tray": "system.tray", "sys-close": "system.closeToTray", "sys-minimize": "system.minimizeToTray",
  "sys-autostart": "system.autostart", "sys-hidden": "system.startHidden",
  "sys-awake": "system.keepAwake", "sys-screen": "system.keepScreenOn", "sys-watch": "system.watchGames",
  "fx-launch": "effects.launchAnimation", "fx-color": "effects.gameColor", "fx-tilt": "effects.tilt",
  "fx-cascade": "effects.cascade", "fx-recent": "effects.recent", "fx-motion": "effects.consoleMotion",
  "fx-wave": "effects.wave", "fx-depth": "effects.depthOfField", "fx-inertia": "effects.inertia",
  "fx-mblur": "effects.motionBlur", "fx-dirbg": "effects.directionalBg", "fx-reflect": "effects.reflection",
  "fx-shape": "effects.consoleShape", "fx-lift": "effects.lift", "fx-scale": "effects.scale",
  "fx-nscale": "effects.neighborScale",
  "covers-steam": "covers.steamSearch",
  "log-dir": "log.dir", "log-level": "log.level",
  "upd-auto": "updates.auto", "upd-when": "updates.when", "upd-action": "updates.action",
  "pad-toggle": "gamepad.toggle", "pad-trigger": "gamepad.trigger", "pad-hold": "gamepad.holdMs",
};
const getPath = (o, path) => path.split(".").reduce((v, k) => v?.[k], o);
function setPath(o, path, value) {
  const keys = path.split("."), last = keys.pop();
  keys.reduce((v, k) => (v[k] ??= {}), o)[last] = value;
}
// Liste à valeurs numériques (data-num) : enregistrée comme un nombre.
const fieldValue = (n) => n.type === "checkbox" ? n.checked
  : n.type === "range" || "num" in n.dataset ? Number(n.value) : n.value.trim();
function setField(n, value) {
  if (n.type === "checkbox") n.checked = !!value;
  else n.value = value ?? "";
  if (n.type === "range") $(n.id + "-val").textContent = n.value + " %";
}

for (const n of document.querySelectorAll(".s-page input[type=range]")) {
  n.addEventListener("input", () => { $(n.id + "-val").textContent = n.value + " %"; });
}

// Les cases à cocher n'ont pas de bouton « Par défaut » : l'interrupteur suffit.
const defaults = { values: null, buttons: [] };
function addDefaultButtons() {
  const add = (ctl, isDefault, reset) => {
    const b = el("button", { className: "def", textContent: "Par défaut", title: "Revenir à la valeur par défaut" });
    b.onclick = () => { reset(); refreshSettings(); };
    ctl.append(b);
    defaults.buttons.push({ b, isDefault });
  };
  for (const [id, path] of Object.entries(FIELDS)) {
    const n = $(id);
    if (n.type === "checkbox") continue;
    add(n.closest(".ctl"), () => fieldValue(n) === (getPath(defaults.values, path) ?? ""),
      () => setField(n, getPath(defaults.values, path)));
  }
  for (const [id, key] of [["key-fullscreen", "fullscreen"], ["key-fps", "fps"], ["key-show", "showWindow"], ["key-minimize", "minimizeWindow"]]) {
    add($(id).closest(".ctl"), () => keyBoxes[key]?.get() === (defaults.values?.shortcuts?.[key] ?? ""),
      () => keyBoxes[key].set(defaults.values.shortcuts[key]));
  }
}

// État de la page après chaque modification : boutons « Par défaut », cases liées,
// launchers désactivés, et « modifications non enregistrées ».
let savedSettings = "";
function refreshSettings() {
  if (!readSettings) return;
  for (const { b, isDefault } of defaults.buttons) b.disabled = !defaults.values || isDefault();
  // Une case grisée garde sa valeur : elle revient telle quelle avec une autre forme.
  $("fx-wave").disabled = $("fx-shape").value === "carousel";
  $("fx-mblur").disabled = !$("fx-inertia").checked;
  $("sys-close").disabled = $("sys-minimize").disabled = !$("sys-tray").checked;
  $("sys-hidden").disabled = !$("sys-autostart").checked;
  $("sys-screen").disabled = !$("sys-awake").checked;
  $("upd-when").disabled = $("upd-action").disabled = !$("upd-auto").checked;
  $("pad-trigger").disabled = !$("pad-toggle").checked;
  $("pad-hold").disabled = !$("pad-toggle").checked || $("pad-trigger").value !== "hold";
  for (const id of ["steam", "epic", "ubisoft", "battlenet", "windows"]) {
    const on = $(id + "-enabled").checked;
    $("sec-" + id).classList.toggle("off", !on);
    document.querySelector(`.s-nav [data-page="${id}"]`).classList.toggle("off", !on);
  }
  const dirty = JSON.stringify(readSettings()) !== savedSettings;
  const status = $("save-status");
  if (dirty && !status.querySelector(".dirty")) {
    status.replaceChildren(el("span", { className: "dirty", textContent: "Modifications non enregistrées" }));
  } else if (!dirty && status.querySelector(".dirty")) {
    status.replaceChildren();
  }
}
$("settings-view").addEventListener("input", refreshSettings);
$("settings-view").addEventListener("change", refreshSettings);

// Rubriques : une page à la fois, la dernière ouverte est gardée.
function showSettingsPage(name) {
  state.settingsPage = name;
  for (const b of $("s-nav").querySelectorAll("button")) b.classList.toggle("active", b.dataset.page === name);
  for (const p of document.querySelectorAll(".s-page")) p.hidden = p.dataset.page !== name;
  $("s-scroll").scrollTop = 0;
}
const settingsPages = [...$("s-nav").querySelectorAll("button")].map(b => b.dataset.page);
for (const b of $("s-nav").querySelectorAll("button")) {
  b.onclick = () => showSettingsPage(b.dataset.page);
  // À la manette, la rubrique s'ouvre dès qu'elle est sélectionnée, comme un onglet.
  b.onfocus = () => { if (document.body.classList.contains("pad") && state.settingsPage !== b.dataset.page) showSettingsPage(b.dataset.page); };
}
function switchSettingsPage(step) {
  const i = settingsPages.indexOf(state.settingsPage);
  const name = settingsPages[(i + step + settingsPages.length) % settingsPages.length];
  showSettingsPage(name);
  focusItem(document.querySelector(`.s-nav [data-page="${name}"]`));
}
showSettingsPage("steam");

const keyBoxes = {};

async function loadSettings() {
  const s = await call("goGetSettings");
  defaults.values = s.defaults;
  for (const [id, path] of Object.entries(FIELDS)) setField($(id), getPath(s, path));

  $("steam-path").placeholder = s.steamDetected ? `Automatique : ${s.steamDetected}` : "Steam n'a pas été trouvé automatiquement";
  $("steam-hint").textContent = s.steamDetected
    ? "Vide : l'emplacement trouvé par Windows. Renseigne-le si Steam est ailleurs."
    : "Steam n'a pas été trouvé automatiquement : indique son dossier (celui qui contient steam.exe).";
  $("epic-data").placeholder = `Automatique : ${s.epicDataDefault}`;
  $("epic-hint").textContent = "Le dossier où le launcher Epic range la liste de tes jeux et son cache du catalogue "
    + "(lancement par Epic et jaquettes). Nouveau launcher : %LOCALAPPDATA%\\com.epicgames.eglv2 ; ancien : le dossier "
    + "qui contient Manifests et Catalog\\catcache.bin. Vide : détection automatique.";
  $("log-dir").placeholder = s.logDirDefault;
  $("log-file").textContent = s.logFile;
  $("about-settings").textContent = s.settingsFile || "";
  $("about-dir").textContent = s.appDir || "";
  $("about-webview").textContent = navigator.userAgent.match(/Edg\/([\d.]+)/)?.[1] ?? "—";

  const lists = {
    steam: folderList($("steam-libraries"), s.steam.libraries || []),
    epic: folderList($("epic-folders"), s.epic.folders || []),
    ubisoft: folderList($("ubisoft-folders"), s.ubisoft.folders || []),
    battlenet: folderList($("battlenet-folders"), s.battlenet.folders || []),
    windows: folderList($("windows-apps"), s.windows.apps || [], { placeholder: "Paquet_éditeur!App", addLabel: "＋ Ajouter un AppId" }),
    other: folderList($("other-folders"), s.other.folders || []),
  };
  keyBoxes.fullscreen = keyBox($("key-fullscreen"), s.shortcuts?.fullscreen);
  keyBoxes.fps = keyBox($("key-fps"), s.shortcuts?.fps);
  keyBoxes.showWindow = keyBox($("key-show"), s.shortcuts?.showWindow);
  keyBoxes.minimizeWindow = keyBox($("key-minimize"), s.shortcuts?.minimizeWindow);
  const clears = { "key-fullscreen": keyBoxes.fullscreen, "key-fps": keyBoxes.fps, "key-show": keyBoxes.showWindow,
    "key-minimize": keyBoxes.minimizeWindow };
  for (const b of document.querySelectorAll("[data-clear]")) b.onclick = () => { clears[b.dataset.clear].clear(); refreshSettings(); };

  readSettings = () => {
    const out = {};
    for (const [id, path] of Object.entries(FIELDS)) setPath(out, path, fieldValue($(id)));
    out.steam.libraries = lists.steam();
    out.epic.folders = lists.epic();
    out.ubisoft.folders = lists.ubisoft();
    out.battlenet.folders = lists.battlenet();
    out.windows.apps = lists.windows();
    out.other = { folders: lists.other() };
    out.shortcuts = Object.fromEntries(Object.entries(keyBoxes).map(([k, box]) => [k, box.get()]));
    return out;
  };
  savedSettings = JSON.stringify(readSettings());
  $("save-status").replaceChildren();
  refreshSettings();
  renderHiddenGames();
}

function renderHiddenGames() {
  const hidden = state.games.filter(g => g.hidden);
  $("hidden-count").textContent = hidden.length || "";
  const box = $("hidden-games");
  if (hidden.length === 0) {
    box.replaceChildren(el("p", { className: "empty", textContent: "Aucun jeu masqué." }));
    return;
  }
  box.replaceChildren(...hidden.map(g => {
    const show = el("button", { className: "btn", textContent: "Réafficher" });
    show.onclick = async () => { try { await call("goSetHidden", g.id, false); scan(); } catch {} };
    return el("div", { className: "srow" },
      el("div", { className: "lbl" }, el("b", { textContent: g.name }), el("small", { textContent: g.label })),
      el("div", { className: "ctl" }, show));
  }));
}

// Boutons « Parcourir… » des champs à un seul dossier.
for (const btn of document.querySelectorAll("[data-browse]")) {
  btn.onclick = async () => {
    const input = $(btn.dataset.browse);
    const path = await call("goPickFolder", input.value.trim() || input.placeholder.replace(/^Automatique : /, "")).catch(() => "");
    if (path) { input.value = path; refreshSettings(); }
  };
}
$("open-log").onclick = () => call("goOpenLog").catch(() => {});

// ---------- Nouvelle version ----------
// État envoyé par Go (goGetUpdate, puis window.onUpdate à chaque changement).
let update = null;
function dateText(unix) {
  return new Date(unix * 1000).toLocaleString("fr-FR", { day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" });
}
function renderUpdate() {
  const u = update;
  if (!u) return;
  const status = $("update-status");
  let text, cls = "";
  if (u.busy === "download") text = `Téléchargement de la version ${u.latest}…`;
  else if (u.busy === "install") text = `Installation de la version ${u.latest} : l'appli va se fermer et revenir.`;
  else if (u.checking) text = "Vérification…";
  else if (u.error) { text = u.error; cls = "error"; }
  else if (u.latest) {
    text = `Version ${u.latest} disponible (tu as la ${u.current}).` + (u.ready ? " Téléchargée, prête à installer." : "");
    cls = "new";
  } else if (u.checkedAt) text = `Tu as la dernière version. Vérifié le ${dateText(u.checkedAt)}.`;
  else text = "Pas encore vérifié.";
  status.textContent = text;
  status.className = cls;
  $("update-title").textContent = u.latest ? "Nouvelle version disponible" : "Nouvelle version";
  const busy = u.checking || !!u.busy;
  $("update-check").disabled = busy;
  $("update-release").hidden = !u.latest;
  $("update-install").hidden = !u.latest;
  $("update-install").disabled = busy;
  $("update-install").textContent = u.portable ? "Remplacer l'exe" : "Installer";
  $("update-install").title = u.portable
    ? "Télécharge le nouvel exe portable, le met à la place de celui-ci et relance l'appli"
    : "Télécharge le setup de la nouvelle version et l'installe par-dessus : l'appli se ferme et revient";
  $("update-badge").textContent = u.latest ? "1" : "";
  // Bouton de l'en-tête : seulement quand une version est disponible (caché en mode console avec l'en-tête).
  const btn = $("update-btn");
  btn.hidden = !u.latest;
  btn.classList.toggle("ready", !!u.ready);
  btn.disabled = !!u.busy;
  btn.innerHTML = u.ready ? "&#xE777;" : "&#xE896;";
  btn.title = u.busy === "install" ? "Installation de la nouvelle version…"
    : u.busy === "download" ? `Téléchargement de la version ${u.latest}…`
    : u.ready ? `Version ${u.latest} téléchargée : cliquer pour l'installer (l'appli se ferme et revient)`
    : `Nouvelle version ${u.latest} disponible : voir dans Paramètres > À propos`;
}
window.onUpdate = (u) => { update = u; renderUpdate(); };
// Menu de l'icône de notification : « Nouvelle version… ».
window.onShowUpdate = () => {
  if (isConsole()) setFullscreen(false);
  if (state.view !== "settings") showView("settings");
  showSettingsPage("about");
};
$("update-check").onclick = () => call("goCheckUpdate").catch(() => {});
$("update-install").onclick = () => call("goInstallUpdate").catch(() => {});
$("update-btn").onclick = () => update?.ready ? call("goInstallUpdate").catch(() => {}) : window.onShowUpdate();
$("update-release").onclick = () => call("goOpenRelease").catch(() => {});
$("open-app-dir").onclick = () => call("goOpenAppDir").catch(() => {});

$("save").onclick = async () => {
  $("save").disabled = true;
  try {
    const values = readSettings();
    const missing = await call("goSaveSettings", values);
    savedSettings = JSON.stringify(values);
    applyPrefs({ effects: values.effects, launch: values.launch, shortcuts: values.shortcuts });
    state.scanning = true;
    $("scanning").hidden = false;
    const status = $("save-status");
    status.replaceChildren("Enregistré. Recherche des jeux en cours…");
    if (missing?.length) {
      status.append(el("br"), el("span", { className: "warn", textContent: "Dossiers introuvables : " + missing.join(", ") }));
    }
  } catch {}
  $("save").disabled = false;
};

// ---------- Raccourcis clavier ----------
// Même écriture que Go (shortcuts.go) : « Ctrl+Alt+Shift+Win+Touche ». keyCode suit la
// disposition du clavier (A d'un clavier AZERTY = A), comme RegisterHotKey.
const KEY_NAMES = { 32: "Space", 13: "Enter", 9: "Tab", 45: "Insert", 46: "Delete", 36: "Home", 35: "End",
  33: "PageUp", 34: "PageDown", 37: "Left", 38: "Up", 39: "Right", 40: "Down", 19: "Pause", 145: "ScrollLock" };
function keyName(e) {
  const k = e.keyCode;
  if ((k >= 65 && k <= 90) || (k >= 48 && k <= 57)) return String.fromCharCode(k);
  if (k >= 112 && k <= 135) return "F" + (k - 111);
  if (k >= 96 && k <= 105) return "Num" + (k - 96);
  return KEY_NAMES[k] || null;
}
const modsOf = (e) => [e.ctrlKey && "Ctrl", e.altKey && "Alt", e.shiftKey && "Shift", e.metaKey && "Win"].filter(Boolean);
function comboOf(e) {
  const name = keyName(e);
  return name ? [...modsOf(e), name].join("+") : null;
}

// Case de raccourci : clic, puis appui sur la touche ou la combinaison ; Échap annule. Pendant
// la saisie, les raccourcis globaux sont retirés : Windows garderait sinon l'appui pour lui
// (on ne pourrait pas mettre « Réduire la fenêtre » sur le raccourci de « Afficher la fenêtre »).
const pauseHotkeys = (on) => call("goPauseHotkeys", on).catch(() => {});
function keyBox(input, value) {
  let before = value || "";
  input.value = before;
  input.placeholder = "Aucun";
  input.onfocus = () => {
    input.classList.add("capture"); input.value = ""; input.placeholder = "Appuie sur une touche…";
    pauseHotkeys(true);
  };
  input.onblur = () => {
    input.classList.remove("capture"); input.value = before; input.placeholder = "Aucun";
    pauseHotkeys(false);
  };
  input.onkeydown = (e) => {
    if (e.key === "Tab" && !modsOf(e).length) return; // passer au champ suivant
    e.preventDefault();
    e.stopPropagation(); // pas d'action de l'appli pendant la saisie
    if (e.key === "Escape") { input.blur(); return; }
    const combo = comboOf(e);
    if (!combo) {
      const mods = modsOf(e);
      input.placeholder = ["Control", "Alt", "Shift", "Meta", "AltGraph"].includes(e.key)
        ? mods.join("+") + "+…" : "Touche non prise en charge";
      return;
    }
    before = combo;
    input.blur();
    refreshSettings();
  };
  input.onkeyup = (e) => { if (!modsOf(e).length && input.classList.contains("capture")) input.placeholder = "Appuie sur une touche…"; };
  return {
    get: () => before,
    clear: () => { before = ""; input.value = ""; },
    set: (v) => { before = v || ""; input.value = before; },
  };
}

addDefaultButtons();

// ---------- Compteur d'images par seconde ----------
const fpsMeter = { on: false, frames: 0, worst: 0, last: 0, start: 0 };
function toggleFps() {
  fpsMeter.on = !fpsMeter.on;
  $("fps").hidden = !fpsMeter.on;
  if (!fpsMeter.on) return;
  fpsMeter.start = fpsMeter.last = performance.now();
  fpsMeter.frames = fpsMeter.worst = 0;
  $("fps").textContent = "… i/s";
  requestAnimationFrame(fpsTick);
}
// Images affichées par seconde (sur une demi-seconde), et la plus longue d'entre elles : une
// image à plus de 33 ms se voit comme un à-coup.
function fpsTick(now) {
  if (!fpsMeter.on) return;
  fpsMeter.worst = Math.max(fpsMeter.worst, now - fpsMeter.last);
  fpsMeter.last = now;
  fpsMeter.frames++;
  if (now - fpsMeter.start >= 500) {
    const fps = Math.round(fpsMeter.frames * 1000 / (now - fpsMeter.start));
    $("fps").textContent = `${fps} i/s · pire image ${Math.round(fpsMeter.worst)} ms`;
    $("fps").className = "fps" + (fps < 30 || fpsMeter.worst > 50 ? " bad" : fps < 50 || fpsMeter.worst > 33 ? " slow" : "");
    fpsMeter.start = now;
    fpsMeter.frames = fpsMeter.worst = 0;
  }
  requestAnimationFrame(fpsTick);
}

// Menu de l'icône de notification, « Mode console » (la fenêtre est déjà réapparue).
window.onConsoleRequested = () => { if (!state.display.fullscreen) setFullscreen(true); };

// Appelé par Go quand le raccourci global a fait réapparaître la fenêtre.
window.onWindowShown = () => { startPad(); };

// ---------- Navigation ----------

function showView(view) {
  state.view = view;
  const settings = view === "settings";
  $("library-view").hidden = settings;
  $("settings-view").hidden = !settings;
  $("library-tools").style.visibility = settings ? "hidden" : "";
  $("title").textContent = settings ? "Paramètres" : "Ma bibliothèque";
  $("settings-btn").textContent = settings ? "← Bibliothèque" : "⚙ Paramètres";
  if (settings) loadSettings().catch(() => {});
  render();
  padHelp();
}

$("settings-btn").onclick = () => showView(state.view === "settings" ? "library" : "settings");
$("search").oninput = (e) => { state.query = e.target.value; render(); };
$("refresh").onclick = scan;
document.addEventListener("keydown", (e) => {
  // Fenêtre réduite (pendant une partie) : elle peut garder le focus, mais ne doit réagir à rien.
  if (state.minimized) { e.preventDefault(); return; }
  if ($("edit-dialog").open) return;
  if (e.ctrlKey && e.key === "f" && state.view === "library") { e.preventDefault(); $("search").focus(); }
  if (e.key === "F5") { e.preventDefault(); scan(); }
  const combo = comboOf(e), keys = prefs.shortcuts || {};
  if (combo && combo === keys.fullscreen) { e.preventDefault(); toggleFullscreen(); return; }
  if (combo && combo === keys.fps) { e.preventDefault(); toggleFps(); return; }
  if (e.key === "Escape") {
    if (state.sheetId) { e.preventDefault(); closeSheet(); return; }
    if (state.display.fullscreen) { e.preventDefault(); setFullscreen(false); return; }
  }
  if (isConsole() && !e.target.closest("input, select")) {
    const dirs = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
    if (dirs[e.key]) { e.preventDefault(); consoleMove(...dirs[e.key]); return; }
    if (e.key === "Enter" && !$("c-info").contains(document.activeElement)) {
      const g = consoleGame();
      if (g) { e.preventDefault(); launch(g); }
    }
  }
  if (e.ctrlKey && ["+", "=", "-", "0"].includes(e.key)) {
    e.preventDefault();
    if (!canResize()) return;
    const size = state.display.cardSize;
    setDisplay({ cardSize: e.key === "0" ? SIZE.normal : size + (e.key === "-" ? -SIZE.step : SIZE.step) });
  }
});
document.addEventListener("contextmenu", (e) => {
  if (!e.target.closest("input")) e.preventDefault(); // garder copier/coller dans les champs
});

// ---------- Manette ----------
// Boutons de la disposition standard (Xbox) : A 0, B 1, X 2, Y 3, LB 4, RB 5,
// LT 6, RT 7, View 8, Menu 9, croix 12-15. Le stick gauche sert aussi de croix.
const PAD = { A: 0, B: 1, X: 2, Y: 3, LB: 4, RB: 5, LT: 6, RT: 7, VIEW: 8, MENU: 9, UP: 12, DOWN: 13, LEFT: 14, RIGHT: 15 };
const pad = { held: {}, next: {}, since: {}, running: false };
// Répétition d'une direction maintenue : toutes les 110 ms ; en mode console avec l'inertie,
// gauche / droite accélèrent jusqu'à un jeu toutes les 50 ms.
function padRepeat(i, heldFor) {
  if (isConsole() && fx().inertia && (i === PAD.LEFT || i === PAD.RIGHT)) return Math.max(50, 110 - heldFor / 20);
  return 110;
}

function padHelp() {
  const items = $("edit-dialog").open || state.sheetId
    ? [["A", "Valider"], ["B", "Fermer"]]
    : isConsole()
      ? [["A", "Jouer"], ["Y", "Favori"], ["X", "Modifier"], ["↑", "Boutons"], ["LB RB", "Onglets"], ["Menu", "Quitter le plein écran"]]
    : state.view === "settings"
      ? [["A", "Valider"], ["LB RB", "Rubriques"], ["B", "Bibliothèque"]]
      : [["A", "Jouer"], ["Y", "Favori"], ["X", "Modifier"], ["LB RB", "Onglets"], ["LT RT", "Taille"],
         ["View", "Vue"], ["Menu", "Plein écran"]];
  $("pad-help").replaceChildren(...items.map(([k, t]) => el("span", {}, el("b", { textContent: k }), t)));
}

function usePad() {
  if (!document.body.classList.contains("pad")) document.body.classList.add("pad");
  padHelp();
}
// La souris reprend la main : plus de mise en avant « manette ».
document.addEventListener("mousemove", () => document.body.classList.remove("pad"));

// Jeux sélectionnables à la manette : rangée « Récemment lancés », puis la grille ou la liste.
const gameItems = () => [...$("recent-row").querySelectorAll(".rcard"), ...$("grid").querySelectorAll(".card, .lrow.game")];
// Carte d'un jeu, dans la grille de préférence (le jeu peut aussi être dans les récents).
const itemFor = (id) => [...$("grid").children, ...$("recent-row").children].find(n => n.dataset.id === id);

// Élément le plus proche dans une direction, d'après la position à l'écran.
function nearest(from, items, dx, dy) {
  const a = from.getBoundingClientRect();
  const ax = a.left + a.width / 2, ay = a.top + a.height / 2;
  let best = null, bestScore = Infinity;
  for (const it of items) {
    if (it === from) continue;
    const b = it.getBoundingClientRect();
    const bx = b.left + b.width / 2, by = b.top + b.height / 2;
    const along = (bx - ax) * dx + (by - ay) * dy;   // distance dans la direction voulue
    const across = Math.abs((bx - ax) * dy) + Math.abs((by - ay) * dx); // écart de côté
    if (along <= 1) continue;
    const score = along + across * 3;
    if (score < bestScore) { bestScore = score; best = it; }
  }
  return best;
}

function focusItem(node) {
  if (!node) return;
  node.focus({ preventScroll: true });
  node.scrollIntoView({ block: "nearest", behavior: "smooth" });
}

// Éléments utilisables dans un conteneur, dans l'ordre de la page.
function focusables(root) {
  return [...root.querySelectorAll("button, select, input, [tabindex]")]
    .filter(n => !n.disabled && n.offsetParent !== null && n.tabIndex >= 0);
}

function moveInOrder(root, step) {
  const list = focusables(root);
  if (!list.length) return;
  const i = list.indexOf(document.activeElement);
  focusItem(list[i < 0 ? 0 : Math.min(list.length - 1, Math.max(0, i + step))]);
}

function padMove(dx, dy) {
  // Liste déroulante sélectionnée : gauche / droite changent sa valeur.
  const active = document.activeElement;
  if (dx && active?.tagName === "SELECT") {
    const i = Math.min(active.options.length - 1, Math.max(0, active.selectedIndex + dx));
    if (i !== active.selectedIndex) { active.selectedIndex = i; active.dispatchEvent(new Event("change", { bubbles: true })); }
    return;
  }
  // Curseur sélectionné : gauche / droite le déplacent.
  if (dx && active?.type === "range") {
    dx > 0 ? active.stepUp() : active.stepDown();
    active.dispatchEvent(new Event("input", { bubbles: true }));
    return;
  }
  if ($("edit-dialog").open) return moveInOrder($("edit-dialog"), dx + dy);
  if (state.sheetId) return moveInOrder($("sheet"), dx + dy);
  if (isConsole()) return consoleMove(dx, dy);
  if (state.view === "settings") return moveInOrder($("settings-view"), dx + dy);
  const items = gameItems();
  if (!items.length) return;
  const cur = document.activeElement;
  if (!items.includes(cur)) return focusItem(items[0]);
  focusItem(nearest(cur, items, dx, dy) ?? cur);
}

function focusedGame() {
  if (state.sheetId) return state.games.find(g => g.id === state.sheetId) || null;
  if (isConsole()) return consoleGame();
  const node = document.activeElement;
  if (!gameItems().includes(node)) return null;
  return state.games.find(g => g.id === node.dataset.id) || null;
}

function switchTab(step) {
  const tabs = [...(isConsole() ? $("c-tabs") : $("tabs")).children];
  const i = tabs.findIndex(t => t.classList.contains("active"));
  tabs[(i + step + tabs.length) % tabs.length]?.click();
  if (!isConsole()) focusItem(gameItems()[0]);
}

function padPress(button) {
  usePad();
  if (launching) return; // animation de lancement en cours
  const dialog = $("edit-dialog").open;
  const inConsoleInfo = isConsole() && $("c-info").contains(document.activeElement);
  switch (button) {
    case PAD.UP: return padMove(0, -1);
    case PAD.DOWN: return padMove(0, 1);
    case PAD.LEFT: return padMove(-1, 0);
    case PAD.RIGHT: return padMove(1, 0);
    case PAD.A: {
      // Sur un jeu (bande du mode console, jaquette ou ligne) : jouer. Sur un bouton : l'activer.
      const onGame = !dialog && !state.sheetId && !inConsoleInfo &&
        (isConsole() || (state.view === "library" && gameItems().includes(document.activeElement)));
      const g = onGame && focusedGame();
      if (g) return launch(g);
      const node = document.activeElement;
      if (node && node !== document.body) node.click();
      return;
    }
    case PAD.B:
      if (dialog) return $("edit-dialog").close();
      if (state.sheetId) return closeSheet();
      if (inConsoleInfo) return document.activeElement.blur();
      if (state.view === "settings" && !isConsole()) return showView("library");
      return;
    case PAD.MENU:
      if (!dialog) toggleFullscreen();
      return;
  }
  if (!dialog && state.view === "settings" && !isConsole()) {
    if (button === PAD.LB) return switchSettingsPage(-1);
    if (button === PAD.RB) return switchSettingsPage(1);
  }
  if (dialog || (state.view !== "library" && !isConsole())) return;
  const g = focusedGame();
  const refocus = () => {
    if (!isConsole() && !state.sheetId) focusItem(itemFor(g?.id));
  };
  switch (button) {
    case PAD.Y: if (g) toggleFavorite(g).then(refocus); return;
    case PAD.X: if (g) openEdit(g); return;
  }
  if (state.sheetId) return;
  switch (button) {
    case PAD.LB: return switchTab(-1);
    case PAD.RB: return switchTab(1);
  }
  if (isConsole()) return; // le reste ne concerne que la bibliothèque
  switch (button) {
    case PAD.LT: case PAD.RT:
      if (state.display.view === "grid") setDisplay({ cardSize: state.display.cardSize + (button === PAD.RT ? 2 : -2) * SIZE.step });
      return;
    case PAD.VIEW: return setDisplay({ view: state.display.view === "grid" ? "list" : "grid" });
  }
}

// Lecture des manettes à chaque image. Les directions se répètent quand on
// les garde enfoncées ; les autres boutons agissent une fois par appui.
// Fenêtre en arrière-plan (un jeu est lancé), réduite ou cachée : la manette est
// ignorée et la boucle s'arrête (elle tournerait sinon à chaque image pendant
// toute la partie) ; elle repart quand la fenêtre revient au premier plan.
const padActive = () => document.hasFocus() && !document.hidden && !state.minimized;
function padLoop(now) {
  if (!padActive()) { pad.held = {}; pad.running = false; return; }
  const pads = navigator.getGamepads ? [...navigator.getGamepads()].filter(Boolean) : [];
  if (!pads.length) { pad.running = false; return; }
  const down = {};
  for (const p of pads) {
    p.buttons.forEach((b, i) => { if (b.pressed) down[i] = true; });
    const [x = 0, y = 0] = p.axes;
    if (y < -0.6) down[PAD.UP] = true;
    if (y > 0.6) down[PAD.DOWN] = true;
    if (x < -0.6) down[PAD.LEFT] = true;
    if (x > 0.6) down[PAD.RIGHT] = true;
  }
  for (const i of Object.keys(down).map(Number)) {
    const repeat = (i >= PAD.UP && i <= PAD.RIGHT) || i === PAD.LT || i === PAD.RT;
    if (!pad.held[i]) { pad.since[i] = now; pad.next[i] = now + 380; padPress(i); }
    else if (repeat && now >= pad.next[i]) { pad.next[i] = now + padRepeat(i, now - pad.since[i]); padPress(i); }
  }
  pad.held = down;
  requestAnimationFrame(padLoop);
}
function startPad() {
  if (pad.running || !padActive()) return;
  pad.running = true;
  requestAnimationFrame(padLoop);
}
window.addEventListener("gamepadconnected", startPad);
window.addEventListener("focus", startPad);
document.addEventListener("visibilitychange", startPad);
startPad(); // manette déjà branchée (elle n'apparaît qu'après un premier appui)

// Présentation enregistrée, puis recherche des jeux.
(async () => {
  try { state.display = { ...state.display, ...(await window.goGetDisplay()) }; } catch {}
  try { window.onWindowState({ maximized: await window.goWindowMaxed() }); } catch {}
  try { applyPrefs(await window.goGetPrefs()); } catch {}
  applyDisplay();
  if (state.display.fullscreen) { state.display.fullscreen = false; setFullscreen(true); }
  // Liste du dernier scan, affichée tout de suite ; le scan lancé ensuite la remplace.
  let shown = false;
  try {
    const cached = await window.goCachedGames();
    if (cached?.length && !state.loaded) { state.games = cached; state.loaded = true; render({ animate: true }); shown = true; }
  } catch {}
  if (!shown) render();
  scan();
  try {
    window.onUpdate(await window.goGetUpdate());
    if (update?.updated) toast(`Mise à jour installée : version ${update.current}`);
  } catch {}
})();
