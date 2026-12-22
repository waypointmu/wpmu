# WaypointMU (wpmu)
# the version comes from version/ and git (scripts/version.sh)
VERSION ?= $(shell ./scripts/version.sh)
PKG := github.com/waypointmu/wpmu/internal/client
LDFLAGS = -s -w -X $(PKG).versionOverride=$(VERSION) -X $(PKG).buildSource=$(shell ./scripts/version.sh source) \
  -X $(PKG).engineSource=$(if $(filter off,$(GOWORK)),,$(shell ./scripts/version.sh source ../waypointmu))
# dependencies come from tagged releases (go.mod); a go.work in a parent folder is ignored unless GOWORK is set
export GOWORK ?= off

.PHONY: alpha beta release all build run test vet vet-windows fmt wiki helpcheck help-fixture help-next compat dist dist-all dist-windows packages clean

all: build

build:
	@test -n "$(VERSION)"
	go build -trimpath -ldflags "$(LDFLAGS)" -o wpmu ./cmd/wpmu

# declare the version being worked on: make alpha V=0.2.0 (then commit version/)
alpha beta release:
	@./scripts/version.sh declare $@ "$(V)"

# go run, as a development build
run:  # with the repository's library copies (libraries are not in the binary); make run ARGS="localhost 4101"
	TFLIBDIR=$(CURDIR)/testdata/libs/tf-lib WPMU_LIBDIR=$(CURDIR)/gtflib WPMU_SCRIPTLIBS=$(CURDIR)/testdata/libs go run ./cmd/wpmu $(ARGS)

test:
	go test ./...

vet:
	go vet ./...

# Windows has no machine here: cross-compile and vet for it (docs/WINDOWS.md)
vet-windows:
	GOOS=windows GOARCH=amd64 go vet ./...
	GOOS=windows GOARCH=arm64 go vet ./...
	GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/wpmu
	GOOS=windows GOARCH=arm64 go build -o /dev/null ./cmd/wpmu

# the compatibility gate: wpmu against goldens recorded from gtf at dc4b40a (testdata/compat/README.md)
compat: build
	python3 scripts/compat.py --bin ./wpmu
	python3 scripts/compat.py --bin ./wpmu --set wpmu-only

fmt:
	gofmt -w cmd internal gtflib help

# validate the help topics and their links (the help package: WPMU_HELP, else ../waypointmu-libs/help/files)
helpcheck:
	go run ./cmd/helpwiki -check

# testdata/libs/help is the help package at the minimum version wpmu requires (helpMinVersion), its manifest beside it; the tests
# read it. make help-fixture WPK=../waypointmu-libs/dist/help-0.1.1.wpk (and set helpMinVersion to that version)
help-fixture:
	@test -n "$(WPK)" || { echo "WPK is required"; exit 2; }
	rm -fr testdata/libs/help
	rm -f testdata/libs/help-*.manifest.json
	mkdir -p testdata/libs/help && cd testdata/libs/help && tar -xf $(abspath $(WPK))
	v=$$(python3 -c 'import json;print(json.load(open("testdata/libs/help/manifest.json"))["version"])') && \
	  mv testdata/libs/help/manifest.json testdata/libs/help-$$v.manifest.json

# testdata/libs-next/help is the NEXT help content: the help package's files as the help repository holds them now, before a release
# of it exists. The tests read it (help_test.go) so that a command added here must have its page before the help is released; the
# pinned release above stays exactly as released (libs_test.go checks that). When the help is released, make help-fixture with it,
# raise helpMinVersion, and make help-next again (it then equals the release).
#   make help-next HELP=../waypointmu-libs/help/files
help-next:
	@test -n "$(HELP)" || { echo "HELP is required: the help/files folder of the help repository"; exit 2; }
	rm -fr testdata/libs-next/help
	mkdir -p testdata/libs-next/help
	cp -R $(HELP)/topics $(HELP)/tf-manual-topics.txt testdata/libs-next/help/

# build the GitHub wiki pages from the help topics into build/wiki (publishing is a separate step: help/README.md)
wiki:
	go run ./cmd/helpwiki -out build/wiki

# The release tarball for this machine: dist/wpmu-VERSION-<os>-<arch>.tar.gz (+ SHA256SUMS)
dist:
	@mkdir -p dist
	@./scripts/dist.sh "$(VERSION)" "$$(go env GOOS)" "$$(go env GOARCH)"
	@./scripts/dist.sh --sums

# The Windows zips (wpmu.exe and the bundled libraries) for amd64 and arm64
dist-windows:
	@mkdir -p dist
	@./scripts/package.sh --windows "$(VERSION)" amd64
	@./scripts/package.sh --windows "$(VERSION)" arm64
	@./scripts/dist.sh --sums

# Every platform the release has (the installer covers all but Windows, which is a zip).
dist-all:
	@mkdir -p dist
	@set -e; for t in linux/amd64 linux/arm64 freebsd/amd64 freebsd/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do \
	  os=$${t%%/*}; rest=$${t#*/}; arch=$${rest%%/*}; arm=""; case "$$rest" in */*) arm=$${rest#*/};; esac; \
	  ./scripts/dist.sh "$(VERSION)" "$$os" "$$arch" "$$arm"; \
	done
	@./scripts/dist.sh --sums

# .deb and .rpm for this machine's Linux architecture (needs nfpm or network for `go run`)
packages:
	@mkdir -p dist
	@./scripts/package.sh "$(VERSION)" "$$(go env GOARCH)" "$$(go env GOARM)"
	@./scripts/dist.sh --sums

clean:
	rm -rf dist wpmu
