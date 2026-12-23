"""Tests de la page de l'appli (internal/ui/web) dans Chromium, avec un faux Go (stub.js).

Lancés par make test-ui, dans un conteneur jetable (image tests/ui/Dockerfile). La page est ouverte
telle quelle depuis le disque : index.html appelle style.css, log.js et app.js à côté d'elle.
Chaque fonction test_* reçoit une page neuve ; un échec n'arrête pas les suivants.
"""

import json
import re
import sys
import traceback
from pathlib import Path

from playwright.sync_api import Page, expect, sync_playwright

ROOT = Path(__file__).resolve().parents[2]
INDEX = (ROOT / "internal" / "ui" / "web" / "index.html").as_uri()
STUB = Path(__file__).with_name("stub.js")


def game(i, name, source="other", label="Autre"):
    return {"id": f"g{i}", "name": name, "defaultName": name, "source": source, "label": label, "cover": "",
            "installDir": f"D:\\Jeux\\{name}", "exe": f"D:\\Jeux\\{name}\\{name}.exe", "hidden": False,
            "favorite": False, "installedAt": 1760000000 + i, "lastPlayed": 0}


CACHED = [game(1, "Celeste"), game(2, "Hades", "steam", "Steam"), game(3, "Outer Wilds")]
SCANNED = CACHED + [game(4, "Tunic", "epic", "Epic")]


def open_page(page: Page, **scenario):
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.add_init_script(f"window.__scenario = {json.dumps(scenario)};")
    page.add_init_script(path=str(STUB))
    page.goto(INDEX)
    page.wait_for_function("window.__calls.some(c => c.name === 'goScan')")
    return errors


def calls(page: Page, name):
    return page.evaluate("(n) => window.__calls.filter(c => c.name === n).map(c => c.args)", name)


def no_errors(page: Page, errors):
    assert not errors, f"erreurs JavaScript : {errors}"
    logged = [a for a in calls(page, "goLog") if a[0] in ("error", "warn")]
    assert not logged, f"erreurs envoyées au journal : {logged}"


def test_cached_list_before_scan(page: Page):
    errors = open_page(page, cached=CACHED, games=SCANNED, holdScan=True)
    # La liste du dernier scan est là tout de suite, pendant que le scan tourne.
    expect(page.locator("#grid .card")).to_have_count(3)
    expect(page.locator("#scanning")).to_be_visible()
    expect(page.locator("#message")).to_have_text("")
    # Le scan la remplace.
    page.evaluate("(g) => window.onScanDone(g)", SCANNED)
    expect(page.locator("#grid .card")).to_have_count(4)
    expect(page.locator("#scanning")).to_be_hidden()
    expect(page.locator('#grid .card[data-id="g4"]')).to_have_count(1)
    no_errors(page, errors)


def test_no_cache(page: Page):
    errors = open_page(page, cached=[], games=SCANNED, holdScan=True)
    expect(page.locator("#message")).to_have_text("Recherche des jeux installés…")
    expect(page.locator("#grid .card")).to_have_count(0)
    page.evaluate("(g) => window.onScanDone(g)", SCANNED)
    expect(page.locator("#grid .card")).to_have_count(4)
    no_errors(page, errors)


def test_scan_finishes(page: Page):
    errors = open_page(page, games=SCANNED)
    expect(page.locator("#grid .card")).to_have_count(4)
    expect(page.locator("#count")).to_have_text("4 jeux")
    page.fill("#search", "hades")
    expect(page.locator("#grid .card")).to_have_count(1)
    no_errors(page, errors)


def open_about(page: Page):
    page.click("#settings-btn")
    expect(page.locator("#settings-view")).to_be_visible()
    page.click('.s-nav button[data-page="about"]')
    expect(page.locator('.s-page[data-page="about"]')).to_be_visible()


def test_update_up_to_date(page: Page):
    errors = open_page(page, games=SCANNED, update={"current": "1.1.0.3", "latest": "", "checkedAt": 1766300000})
    expect(page.locator("#update-badge")).to_be_hidden()
    expect(page.locator("#update-btn")).to_be_hidden()
    open_about(page)
    expect(page.locator("#update-status")).to_contain_text("Tu as la dernière version")
    expect(page.locator("#update-install")).to_be_hidden()
    expect(page.locator("#update-release")).to_be_hidden()
    page.click("#update-check")
    page.wait_for_function("window.__calls.some(c => c.name === 'goCheckUpdate')")
    # Pendant la vérification, le bouton attend.
    page.evaluate("window.onUpdate({current: '1.1.0.3', latest: '', checking: true})")
    expect(page.locator("#update-check")).to_be_disabled()
    expect(page.locator("#update-status")).to_have_text("Vérification…")
    page.evaluate("window.onUpdate({current: '1.1.0.3', latest: '', error: 'GitHub injoignable'})")
    expect(page.locator("#update-status")).to_have_text("GitHub injoignable")
    expect(page.locator("#update-status")).to_have_class("error")
    no_errors(page, errors)


def test_update_available(page: Page):
    upd = {"current": "1.1.0.3", "latest": "1.2.0.0", "url": "https://github.com/x/y/releases/tag/v1.2.0.0", "portable": False}
    errors = open_page(page, games=SCANNED, update=upd)
    expect(page.locator("#update-badge")).to_have_text("1")
    open_about(page)
    expect(page.locator("#update-status")).to_contain_text("Version 1.2.0.0 disponible")
    expect(page.locator("#update-install")).to_have_text("Installer")
    page.click("#update-release")
    page.click("#update-install")
    page.wait_for_function("window.__calls.some(c => c.name === 'goInstallUpdate')")
    assert calls(page, "goOpenRelease") == [[]]
    page.evaluate("(u) => window.onUpdate({...u, busy: 'download'})", upd)
    expect(page.locator("#update-status")).to_have_text("Téléchargement de la version 1.2.0.0…")
    expect(page.locator("#update-install")).to_be_disabled()
    # Exe portable : remplacement de l'exe.
    page.evaluate("(u) => window.onUpdate({...u, portable: true})", upd)
    expect(page.locator("#update-install")).to_have_text("Remplacer l'exe")
    no_errors(page, errors)


def test_update_header_button(page: Page):
    upd = {"current": "1.1.0.3", "latest": "1.2.0.0", "portable": False, "ready": False}
    errors = open_page(page, games=SCANNED, update=upd)
    btn = page.locator("#update-btn")
    # Disponible : la flèche ouvre À propos, rien n'est installé.
    expect(btn).to_be_visible()
    expect(btn).not_to_have_class("update-btn ready")
    btn.click()
    expect(page.locator('.s-page[data-page="about"]')).to_be_visible()
    assert calls(page, "goInstallUpdate") == []
    # Téléchargée : le bouton le signale, et un clic installe.
    page.evaluate("(u) => window.onUpdate({...u, ready: true})", upd)
    expect(btn).to_have_class("ghost update-btn ready")
    expect(btn).to_have_attribute("title", "Version 1.2.0.0 téléchargée : cliquer pour l'installer (l'appli se ferme et revient)")
    expect(page.locator("#update-status")).to_contain_text("prête à installer")
    btn.click()
    page.wait_for_function("window.__calls.some(c => c.name === 'goInstallUpdate')")
    # Pas en mode console.
    page.click("#settings-btn")
    page.click("#fullscreen-btn")
    page.wait_for_function("document.body.classList.contains('console')")
    expect(btn).to_be_hidden()
    no_errors(page, errors)


def test_about_header(page: Page):
    errors = open_page(page, games=SCANNED)
    open_about(page)
    hero = page.locator(".about-hero")
    expect(hero.locator(".about-version")).to_have_text("Version %%VERSION%%")  # remplacé par Go (ui.Page)
    expect(hero.locator(".about-engine")).to_contain_text("Moteur d'affichage : Microsoft Edge WebView2")
    # Plus de ligne « Version » en double dans la liste.
    rows = page.locator('.s-page[data-page="about"] .srow b')
    expect(rows.filter(has_text=re.compile(r"^(Version|Moteur d'affichage)$"))).to_have_count(0)
    no_errors(page, errors)


def test_update_from_tray_menu(page: Page):
    errors = open_page(page, games=SCANNED)
    page.evaluate("window.onShowUpdate()")
    expect(page.locator("#settings-view")).to_be_visible()
    expect(page.locator('.s-page[data-page="about"]')).to_be_visible()
    no_errors(page, errors)


def test_updated_toast(page: Page):
    errors = open_page(page, games=SCANNED, update={"current": "1.2.0.0", "latest": "", "updated": True})
    expect(page.locator("#toast")).to_have_text("Mise à jour installée : version 1.2.0.0")
    no_errors(page, errors)


def test_save_settings(page: Page):
    errors = open_page(page, games=SCANNED)
    open_about(page)
    expect(page.locator("#upd-auto")).to_be_checked()
    expect(page.locator("#upd-when")).to_have_value("daily")
    page.select_option("#upd-when", "6h")
    page.select_option("#upd-action", "download")
    # Sans vérification automatique, « Quand » et l'action ne s'appliquent pas.
    page.locator('label.switch:has(#upd-auto)').click()
    expect(page.locator("#upd-when")).to_be_disabled()
    expect(page.locator("#upd-action")).to_be_disabled()
    page.locator('label.switch:has(#upd-auto)').click()
    page.click('.s-nav button[data-page="system"]')
    expect(page.locator("#sys-watch")).to_be_checked()
    page.locator('label.switch:has(#sys-watch)').click()
    expect(page.locator("#save-status")).to_contain_text("Modifications non enregistrées")
    page.click("#save")
    page.wait_for_function("window.__calls.some(c => c.name === 'goSaveSettings')")
    saved = calls(page, "goSaveSettings")[0][0]
    assert saved["system"]["watchGames"] is False, saved["system"]
    assert saved["updates"] == {"auto": True, "when": "6h", "action": "download"}, saved["updates"]
    no_errors(page, errors)


def test_gamepad_settings(page: Page):
    errors = open_page(page, games=SCANNED)
    page.click("#settings-btn")
    page.click('.s-nav button[data-page="shortcuts"]')
    # Désactivé par défaut : déclenchement et durée grisés.
    expect(page.locator("#pad-toggle")).not_to_be_checked()
    expect(page.locator("#pad-trigger")).to_be_disabled()
    expect(page.locator("#pad-hold")).to_be_disabled()
    page.locator('label.switch:has(#pad-toggle)').click()
    expect(page.locator("#pad-trigger")).to_be_enabled()
    # La durée ne compte que pour un maintien.
    expect(page.locator("#pad-hold")).to_be_disabled()
    page.select_option("#pad-trigger", "hold")
    expect(page.locator("#pad-hold")).to_be_enabled()
    page.select_option("#pad-hold", "2000")
    page.click("#save")
    page.wait_for_function("window.__calls.some(c => c.name === 'goSaveSettings')")
    saved = calls(page, "goSaveSettings")[0][0]
    assert saved["gamepad"] == {"toggle": True, "trigger": "hold", "holdMs": 2000}, saved["gamepad"]
    no_errors(page, errors)


def main():
    tests = [(name, fn) for name, fn in globals().items() if name.startswith("test_") and callable(fn)]
    if len(sys.argv) > 1:
        tests = [(n, f) for n, f in tests if any(a in n for a in sys.argv[1:])]
    failed = 0
    with sync_playwright() as p:
        browser = p.chromium.launch()
        for name, fn in tests:
            context = browser.new_context(viewport={"width": 1280, "height": 800}, locale="fr-FR")
            page = context.new_page()
            try:
                fn(page)
                print(f"ok    {name}")
            except Exception:
                failed += 1
                print(f"ÉCHEC {name}")
                traceback.print_exc()
            finally:
                context.close()
        browser.close()
    print(f"{len(tests) - failed}/{len(tests)} tests réussis")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
