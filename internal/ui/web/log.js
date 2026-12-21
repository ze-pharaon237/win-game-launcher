// Journal de l'appli (goLog) : erreurs JavaScript, promesses rejetées sans traitement,
// console.error et console.warn. Script à part, avant le principal, pour noter aussi une
// erreur de syntaxe de celui-ci. Les erreurs renvoyées par Go (call) y sont déjà notées.
(() => {
  const send = (level, msg) => { try { window.goLog?.(level, String(msg)).catch(() => {}); } catch {} };
  const text = (v) => v instanceof Error ? (v.stack || String(v)) : typeof v === "string" ? v : (() => {
    try { return JSON.stringify(v); } catch { return String(v); }
  })();
  window.addEventListener("error", (e) => {
    send("error", e.error ? text(e.error) : `${e.message} (${e.filename}:${e.lineno}:${e.colno})`);
  });
  window.addEventListener("unhandledrejection", (e) => {
    if (!e.reason?.fromGo) send("error", "promesse rejetée : " + text(e.reason));
  });
  for (const level of ["error", "warn"]) {
    const orig = console[level].bind(console);
    console[level] = (...args) => { orig(...args); send(level, args.map(text).join(" ")); };
  }
})();
