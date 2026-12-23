// Faux Go pour tester la page dans Chromium (test_page.py) : les fonctions go* que l'appli lie à
// la page (internal/app/app_windows.go), avec des réponses réglées par window.__scenario (posé
// par le test avant le chargement). Chaque appel est noté dans window.__calls.
(() => {
  const sc = Object.assign({
    cached: [],          // goCachedGames : liste du dernier scan
    games: [],           // résultat du scan (onScanDone)
    holdScan: false,     // true : le scan ne finit pas tout seul (le test appelle onScanDone)
    update: { current: "1.1.0.3", latest: "", url: "", checking: false, busy: "", error: "", checkedAt: 0,
      portable: false, ready: false, updated: false },
  }, window.__scenario || {});
  window.__calls = [];
  const note = (name, args) => window.__calls.push({ name, args: JSON.parse(JSON.stringify(args)) });
  const fn = (name, impl = () => null) => {
    window[name] = async (...args) => { note(name, args); return impl(...args); };
  };

  const settings = {
    steam: { enabled: true, path: "", libraries: [] }, epic: { enabled: true, dataDir: "", folders: [] },
    ubisoft: { enabled: true, registry: true, folders: [] }, battlenet: { enabled: true, registry: true, folders: [] },
    windows: { enabled: true, apps: [] }, other: { folders: ["D:\\Jeux"] },
    launch: { minimize: true },
    system: { tray: true, closeToTray: false, minimizeToTray: false, autostart: false, startHidden: true,
      keepAwake: true, keepScreenOn: true, watchGames: true },
    effects: { launchAnimation: true, gameColor: true, tilt: true, cascade: true, consoleMotion: true, recent: true,
      consoleShape: "flat", wave: true, depthOfField: true, inertia: true, motionBlur: false, directionalBg: true,
      reflection: true, scale: 20, neighborScale: 45, lift: 24 },
    shortcuts: { fullscreen: "F11", fps: "F3", showWindow: "", minimizeWindow: "" },
    gamepad: { toggle: false, trigger: "press", holdMs: 1000 },
    covers: { steamSearch: true }, log: { dir: "", level: "info" },
    updates: { auto: true, when: "daily", action: "notify", lastCheck: 0 },
    display: { view: "grid", cardSize: 170, sort: "name", fullscreen: false },
  };

  fn("goLog");
  fn("goGetDisplay", () => ({ view: "grid", cardSize: 170, sort: "name", fullscreen: false }));
  fn("goWindowMaxed", () => false);
  fn("goGetPrefs", () => ({ effects: settings.effects, launch: settings.launch, shortcuts: settings.shortcuts }));
  fn("goCachedGames", () => sc.cached);
  fn("goScan", () => { if (!sc.holdScan) setTimeout(() => window.onScanDone(JSON.parse(JSON.stringify(sc.games))), 30); });
  fn("goGetSettings", () => ({
    ...settings, steamDetected: "C:\\Steam", epicDataDefault: "C:\\Epic", logDirDefault: "D:\\GL\\logs",
    appDir: "D:\\GL", logFile: "D:\\GL\\logs\\x.log", settingsFile: "D:\\GL\\settings.json",
    defaults: settings,
  }));
  fn("goSaveSettings", () => []);
  fn("goGetUpdate", () => sc.update);
  fn("goCheckUpdate");
  fn("goInstallUpdate");
  fn("goOpenRelease");
  for (const name of ["goLaunch", "goOpenFolder", "goOpenLog", "goOpenAppDir", "goCoverFailed", "goPickFolder",
    "goEditGame", "goSetHidden", "goSetFavorite", "goSaveDisplay", "goGameDetails", "goWindow", "goPauseHotkeys"]) fn(name);
  fn("goExeCandidates", () => ({ candidates: [], current: "", custom: "" }));
  fn("goSetFullscreen", (on) => on);
})();
