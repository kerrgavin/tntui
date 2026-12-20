# Go packages are listed explicitly so the go tool never walks 5etools-src/.
PKGS    := ./cmd/... ./internal/...
GODIRS  := cmd internal
BIN     := bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X tntui/internal/version.Version=$(VERSION)

DATA    ?= 5etools-src/data
PACKS   ?= packs
PREFIX  ?= $(HOME)/.local

.PHONY: all build install test vet fmt fmt-check packs srd-packs bench clean

all: build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN)/tntui ./cmd/tntui
	go build -ldflags "$(LDFLAGS)" -o $(BIN)/tntui-pack ./cmd/tntui-pack

test:
	go test $(PKGS)

vet:
	go vet $(PKGS)

fmt:
	gofmt -w $(GODIRS)

fmt-check:
	@out="$$(gofmt -l $(GODIRS))"; \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

packs: build
	$(BIN)/tntui-pack build --data $(DATA) --out $(PACKS)

# SRD-only packs (CC-BY-4.0): SRD 5.1 and 5.2, in srd-packs/, the only packs
# in git. Compare them with the SRD itself (tools/srdcheck.py) before
# committing new ones.
srd-packs: build
	$(BIN)/tntui-pack build --data $(DATA) --srd both --out srd-packs

# Installs the binaries to $(PREFIX)/bin and the packs to
# $(PREFIX)/share/tntui/packs, where tntui finds them when run outside this
# folder: those in $(PACKS) if you've built any, else the SRD packs. On WSL
# this also takes them off the Windows drive (/mnt/c, /mnt/d), where
# launching takes about twice as long.
#
# Packs already installed are overwritten by name, never deleted: packs made
# in the app live there too. The catalog cache is copied if there is one (-p
# keeps the times it checks); tntui rewrites it when the folder has changed.
install: build
	install -d $(PREFIX)/bin $(PREFIX)/share/tntui/packs
	install -m 755 $(BIN)/tntui $(BIN)/tntui-pack $(PREFIX)/bin/
	@from=$(PACKS); ls $$from/*.pack >/dev/null 2>&1 || from=srd-packs; \
	echo "installing the packs in $$from"; \
	cp -p $$from/*.pack $(PREFIX)/share/tntui/packs/ && \
	if [ -f $$from/.catalog-cache ]; then cp -p $$from/.catalog-cache $(PREFIX)/share/tntui/packs/; fi

# Interaction latency (one user action through the whole app, frame drawn),
# in-process startup, search and rendering; then exec → first frame through
# a pseudo-terminal. Targets are in docs/development.md.
bench: build
	go test -run '^$$' -bench 'Startup|App|ClassesLevel|ItemsKey' -benchmem ./internal/contexts
	go test -run '^$$' -bench 'SearchReal|RenderLarge|LoadRealPacks|BuildAttachments|SetEnabledSources' -benchmem ./internal/search ./internal/render ./internal/catalog
	python3 -I tools/bench/launch.py --bin $(BIN)/tntui --packs $(PACKS)

clean:
	rm -rf $(BIN)
