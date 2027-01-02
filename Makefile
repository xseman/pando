PREFIX ?= $(HOME)/.local
# Stamped into the binary: `pando version`, and what the update check compares
# against. A build without it reports "dev" and is never offered an update.
VERSION ?= dev
GOFUMPT ?= go run mvdan.cc/gofumpt@v0.12.0
GOLANGCI_PKG ?= github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.0
GOLANGCI ?= go run $(GOLANGCI_PKG)
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.11.0

# Every tape records in /tmp/pando-demo, the path its GIF shows, with pando's
# state in /tmp/pando-state. Where bwrap is (Linux) each tape gets a /tmp of
# its own, /tmp/pando-rec/<tape>, so they all record at once; elsewhere they
# share the real one and record one at a time.
TAPES ?= markdown lsp groups diff quickopen usage tui resume hero
PLATES := docs/demo/bg.png docs/demo/bg-hero.png
BWRAP := $(shell command -v bwrap 2>/dev/null)
JOBS ?= $(if $(BWRAP),$(words $(TAPES)),1)

BENCHSTAT ?= go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261009192801-be2c69fb417e
BENCH_PKGS ?= ./internal/ui ./internal/daemon
BENCH ?= .
BASE ?= HEAD
PROF ?= ViewFile
PROF_PKG ?= ./internal/ui

.PHONY: build install test lint vuln fmt bench bench-cmp profile android android-lint android-fmt clean demo $(addprefix demo-,$(TAPES))

build:
	go build -ldflags "-X github.com/xseman/pando/internal/update.Version=$(VERSION)" -o pando .

install: build
	install -Dm755 pando $(PREFIX)/bin/pando

test:
	go vet ./...
	go test -race ./...
	go test -run '^TestAllocBudgets$$' ./internal/ui

# The style gate: gofumpt formatting plus the linters in .golangci.yml, then
# the Windows build: built for this machine, run as if on Windows. Its tests
# drive a unix daemon, so only the code is linted there.
lint:
	$(GOLANGCI) run
	go run -exec "env GOOS=windows" $(GOLANGCI_PKG) run --tests=false

# The known vulnerabilities pando's code reaches, those of the standard
# library of the Go in go.mod too: that one ends up in the release binaries.
vuln:
	$(GOVULNCHECK) ./...

fmt:
	$(GOFUMPT) -w .

# The benchmarks, 6 runs each, the sample benchstat needs: make bench > a.txt.
BENCH_RUN = go test -run '^$$' -bench '$(BENCH)' -benchmem -count 6 $(BENCH_PKGS)

bench:
	@$(BENCH_RUN)

# The working tree against BASE (a commit, HEAD by default), both measured
# here, then compared: time, bytes and allocations per op, with p-values.
bench-cmp:
	@d=$$(mktemp -d); git worktree add -q --detach $$d/base $(BASE) && \
	(cd $$d/base && $(BENCH_RUN) > $$d/old.txt); \
	$(BENCH_RUN) > $$d/new.txt && (cd $$d && $(BENCHSTAT) $(BASE)=old.txt tree=new.txt); \
	s=$$?; git worktree remove --force $$d/base; rm -rf $$d; exit $$s

# CPU and allocation profiles of one benchmark, into prof/: make profile
# PROF=Output PROF_PKG=./internal/daemon. The flame graphs: View > Flame Graph.
profile:
	@mkdir -p prof
	go test -run '^$$' -bench '^Benchmark$(PROF)$$' -benchtime 3s -cpuprofile prof/cpu.out -memprofile prof/mem.out -o prof/pando.test $(PROF_PKG)
	@echo "go tool pprof -http=: prof/cpu.out"
	@echo "go tool pprof -http=: -sample_index=alloc_space prof/mem.out"

# The Android app, tested and built into the APK the last line names. Needs a
# JDK, 21 or newer, and the Android SDK in ANDROID_HOME.
APK := android/build/outputs/apk/release/pando-release.apk

android:
	cd android && ./gradlew --quiet testDebugUnitTest assembleRelease
	@echo $(APK)

# The style gate of its Kotlin: ktlint, with the patterns of .golangci.yml it
# has no rule for in android/rules, then Android's own lint.
android-lint:
	cd android && ./gradlew --quiet :rules:test :rules:ktlint lintRelease

android-fmt:
	cd android && ./gradlew --quiet :rules:ktlintFormat

# Needs vhs v2, ffmpeg, jq, gopls and claude. One tape: make demo-lsp.
demo: install $(PLATES)
	$(MAKE) -j$(JOBS) $(addprefix demo-,$(TAPES))

# The plates around the GIFs and the hero (MarginFill), built, not kept: width,
# height and margin are those of settings.tape and hero.tape.
docs/demo/bg.png: docs/demo/bg.sh
	$< $@ 1318 858 32

docs/demo/bg-hero.png: docs/demo/bg.sh
	$< $@ 1593 870 32

# A tape leaves its daemon running; each recipe stops it, pass or fail. That of
# the hero is first on a phone, when adb has an emulator to picture it on.
$(addprefix demo-,$(TAPES)): demo-%: install $(PLATES)
	t=$(if $(BWRAP),/tmp/pando-rec/$*,/tmp); $(if $(BWRAP),rm -rf "$${t:?}" && mkdir -p $$t &&) \
	$(if $(BWRAP),bwrap --dev-bind / / --bind $$t /tmp) vhs docs/demo/$*.tape \
	$(if $(filter hero,$*),&& docs/demo/phone.sh $$t/pando-state); \
	s=$$?; PANDO_RUNTIME_DIR=$$t/pando-state/run pando stop >/dev/null 2>&1; exit $$s

clean:
	rm -f pando
