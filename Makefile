# À lancer depuis Linux ou WSL : make <cible>. Il faut seulement Docker : chaque commande Go tourne
# dans un conteneur jetable (docker run --rm), rien n'est installé ni sous Linux ni sous Windows.
# Le cache Go reste dans le projet (.cache/) pour ne pas tout retélécharger, et les conteneurs
# tournent avec ton utilisateur pour que les fichiers créés t'appartiennent.
APP        := ngblays-game-launcher
DIST_DIR   := dist
# Version : une seule source, le fichier VERSION à la racine (X.Y.Z.W, W = numéro de build). Lue
# aussi par main.go (go:embed) ; reportée dans les propriétés de l'exe, le nom et les propriétés du
# setup. W augmente de 1 à chaque make build (cible build-number), pas avec make setup/dist/all :
# la CI (release.yml) construit ainsi exactement la version du fichier.
# Lue à chaque utilisation (=, pas :=) : les recettes qui suivent build-number voient le nouveau numéro.
VERSION     = $(shell tr -d ' \r\n' < VERSION)
EXE        := $(DIST_DIR)/$(APP).exe
SETUP       = $(DIST_DIR)/$(APP)-setup-$(VERSION).exe
PORTABLE    = $(DIST_DIR)/$(APP)-portable-$(VERSION).exe

GO_IMAGE   := golang:1.26-bookworm
# Image de makensis (NSIS 3) : l'image Go + le paquet nsis (installer/Dockerfile), construite une fois.
NSIS_IMAGE := ngblays-game-launcher-nsis
# Image des tests de la page : l'image Playwright de Microsoft + le paquet Python playwright
# (tests/ui/Dockerfile), construite une fois.
UITEST_IMAGE := ngblays-game-launcher-uitest
WINRES     := github.com/tc-hib/go-winres@v0.3.3
# Ressource Windows (icône + version) : go build l'intègre si elle est à côté de main.go.
SYSO       := rsrc_windows_amd64.syso

DOCKER_RUN := docker run --rm -u $(shell id -u):$(shell id -g) \
  -v "$(CURDIR)":/src -w /src \
  -e HOME=/tmp \
  -e GOCACHE=/src/.cache/go-build \
  -e GOMODCACHE=/src/.cache/gomod \
  -e GOFLAGS=-modcacherw
GO         := $(DOCKER_RUN) $(GO_IMAGE) go
GO_WIN     := $(DOCKER_RUN) -e GOOS=windows -e GOARCH=amd64 -e CGO_ENABLED=0 $(GO_IMAGE) go

.DEFAULT_GOAL := help
# Les cibles écrivent dans les mêmes fichiers (go.mod, .syso, dist/) : jamais en parallèle.
.NOTPARALLEL:
.PHONY: help all version-check build-number exe tidy test test-ui test-live vet fmt icons build nsis-image uitest-image setup installer dist \
  clean clean-cache

help:
	@echo "À lancer depuis Linux ou WSL, avec Docker (conteneurs jetables). Version : $(VERSION)"
	@echo
	@echo "make all         : tidy + test + vet + exe + setup (version inchangée)"
	@echo "make build       : numéro de build + 1 dans VERSION, puis compile $(EXE) (Windows amd64, avec icône et version)"
	@echo "make exe         : compile $(EXE) sans changer la version"
	@echo "make setup       : exe + installeur $(SETUP) (NSIS, sans droits admin) ; alias : make installer"
	@echo "make dist        : test + vet + setup + $(PORTABLE) + $(DIST_DIR)/SHA256SUMS.txt (ce que publie la release GitHub)"
	@echo "make test        : tests Go de tous les packages (sous Linux)"
	@echo "make test-ui     : tests de la page dans Chromium, avec un faux Go (Playwright, tests/ui)"
	@echo "make test-live   : recherche de jaquettes contre le vrai Steam Store (réseau nécessaire)"
	@echo "make vet         : go vet pour Linux et pour Windows"
	@echo "make tidy        : go mod tidy"
	@echo "make fmt         : gofmt"
	@echo "make icons       : redessine les icônes depuis assets/logo.jpeg (tools/mkicon)"
	@echo "make nsis-image  : (re)construit l'image Docker $(NSIS_IMAGE) (installer/Dockerfile)"
	@echo "make uitest-image: (re)construit l'image Docker $(UITEST_IMAGE) (tests/ui/Dockerfile)"
	@echo "make clean       : supprime l'exe, les setups, les portables et SHA256SUMS de $(DIST_DIR)/ (garde les données d'essai)"
	@echo "make clean-cache : supprime le cache Go du projet (.cache/)"

all: tidy test vet setup

# Windows exige 4 nombres ≤ 65535 (propriétés de l'exe et du setup).
version-check:
	@echo "$(VERSION)" | grep -Eq '^[0-9]{1,5}(\.[0-9]{1,5}){3}$$' \
	  && echo "$(VERSION)" | tr . '\n' | awk '$$1 > 65535 { exit 1 }' \
	  || { echo "VERSION : « $(VERSION) » doit être de la forme X.Y.Z.W (nombres ≤ 65535)"; exit 1; }

# Numéro de build (W) + 1 dans VERSION, seulement avec make build.
build-number: version-check
	@old="$(VERSION)"; \
	new=$$(echo "$$old" | awk -F. '$$4 < 65535 { printf "%s.%s.%s.%d", $$1, $$2, $$3, $$4 + 1 }'); \
	test -n "$$new" || { echo "VERSION : numéro de build déjà au maximum (65535) dans $$old"; exit 1; }; \
	echo "$$new" > VERSION; \
	echo "→ version $$old → $$new"

tidy:
	$(GO) mod tidy

test:
	$(GO) test ./...

# La page telle quelle (index.html + style.css, log.js, app.js), ouverte dans Chromium avec de
# fausses fonctions go* (tests/ui/stub.js). make test-ui ARGS=update : seulement les tests dont
# le nom contient « update ».
test-ui: uitest-image
	$(DOCKER_RUN) $(UITEST_IMAGE) python3 tests/ui/test_page.py $(ARGS)

uitest-image:
	docker build -q -t $(UITEST_IMAGE) tests/ui >/dev/null

test-live:
	$(GO) test -tags live -run TestLiveCovers -v ./internal/media

# Les packages propres à Windows (internal/app, internal/win) ne sont vérifiés que par le second vet.
vet:
	$(GO) vet ./...
	$(GO_WIN) vet ./...

fmt:
	$(DOCKER_RUN) $(GO_IMAGE) gofmt -l -w main.go internal tools

# Sorties : internal/ui/web/logo.png, assets/winres/icon-*.png, assets/ngblays-game-launcher.ico.
# À relancer seulement si assets/logo.jpeg change.
icons:
	$(GO) run tools/mkicon/main.go

# Exe de développement : numéro de build + 1, puis compilation.
build: build-number exe

# go-winres assemble icônes et version en $(SYSO), utile seulement le temps de go build :
# supprimée ensuite, même si la compilation échoue.
exe: version-check
	@mkdir -p $(DIST_DIR)
	@trap 'rm -f $(SYSO)' EXIT; \
	set -e; \
	echo "→ ressource Windows ($(SYSO))"; \
	$(GO) run $(WINRES) make --in assets/winres/winres.json --out rsrc \
	  --arch amd64 --product-version "$(VERSION)" --file-version "$(VERSION)"; \
	echo "→ compilation"; \
	$(GO_WIN) build -trimpath -ldflags "-H windowsgui -s -w" -o $(EXE) .
	@echo "→ $(EXE)"

nsis-image:
	docker build -q -t $(NSIS_IMAGE) installer >/dev/null

# installer/setup.nsi : installation par utilisateur, mise à jour par-dessus. Avertissements = erreurs.
setup: exe nsis-image
	$(DOCKER_RUN) $(NSIS_IMAGE) makensis -V2 -WX \
	  -DVERSION="$(VERSION)" \
	  -DEXE=/src/$(EXE) \
	  -DICON=/src/assets/$(APP).ico \
	  -DOUTFILE=/src/$(SETUP) \
	  installer/setup.nsi
	@echo "→ $(SETUP)"

installer: setup

# Fichiers de la release GitHub (.github/workflows/release.yml) : setup, exe portable (le même
# exe, nommé avec sa version) et leurs empreintes.
dist: test vet setup
	cp $(EXE) $(PORTABLE)
	cd $(DIST_DIR) && sha256sum $(notdir $(SETUP)) $(notdir $(PORTABLE)) > SHA256SUMS.txt
	@cat $(DIST_DIR)/SHA256SUMS.txt

# dist/ sert aussi de dossier d'essai (réglages, jaquettes, journaux écrits à côté de l'exe) : gardés.
clean:
	rm -f $(EXE) $(DIST_DIR)/$(APP)-setup-*.exe $(DIST_DIR)/$(APP)-portable-*.exe $(DIST_DIR)/SHA256SUMS.txt $(SYSO)

clean-cache:
	rm -rf .cache
