PREFIX ?= $(HOME)/.local
# Stamped into the binary: `pando version`, and what the update check compares
# against. A build without it reports "dev" and is never offered an update.
VERSION ?= dev
GOFUMPT ?= go run mvdan.cc/gofumpt@v0.12.0
GOLANGCI_PKG ?= github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.0
GOLANGCI ?= go run $(GOLANGCI_PKG)

# Every tape records in /tmp/pando-demo, the path its GIF shows, with pando's
# state in /tmp/pando-state. Where bwrap is (Linux) each tape gets a /tmp of
# its own, /tmp/pando-rec/<tape>, so they all record at once; elsewhere they
# share the real one and record one at a time.
TAPES ?= markdown lsp groups diff quickopen usage tui resume hero
BWRAP := $(shell command -v bwrap 2>/dev/null)
JOBS ?= $(if $(BWRAP),$(words $(TAPES)),1)

BENCHSTAT ?= go run golang.org/x/perf/cmd/benchstat@v0.0.0-20261009192801-be2c69fb417e
BENCH_PKGS ?= ./internal/ui ./internal/daemon
BENCH ?= .
BASE ?= HEAD
PROF ?= ViewFile
PROF_PKG ?= ./internal/ui

.PHONY: build install test lint fmt bench bench-cmp profile clean demo $(addprefix demo-,$(TAPES))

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

# Needs vhs v0.10 or v0.11 (v0.12 records but writes no GIF: vhs#787),
# ttyd, ffmpeg, a Chrome, jq, gopls and claude. One tape: make demo-lsp.
demo: install docs/demo/bg.png
	$(MAKE) -j$(JOBS) $(addprefix demo-,$(TAPES))

# A tape leaves its daemon running; each recipe stops it, pass or fail.
# The apricot to coral gradient around every GIF (settings.tape's MarginFill),
# built, not kept: four corner colors interpolated over a small image vhs
# scales up.
docs/demo/bg.png:
	ffmpeg -v error -y -f lavfi -i color=s=66x42 -frames:v 1 \
		-vf "format=rgb24,geq=r='(255*(W-1-X)*(H-1-Y)+248*X*(H-1-Y)+248*(W-1-X)*Y+234*X*Y)/((W-1)*(H-1))':g='(223*(W-1-X)*(H-1-Y)+174*X*(H-1-Y)+174*(W-1-X)*Y+127*X*Y)/((W-1)*(H-1))':b='(192*(W-1-X)*(H-1-Y)+112*X*(H-1-Y)+112*(W-1-X)*Y+118*X*Y)/((W-1)*(H-1))'" $@

$(addprefix demo-,$(TAPES)): demo-%: install docs/demo/bg.png
	t=$(if $(BWRAP),/tmp/pando-rec/$*,/tmp); $(if $(BWRAP),rm -rf "$${t:?}" && mkdir -p $$t &&) \
	$(if $(BWRAP),bwrap --dev-bind / / --bind $$t /tmp) vhs docs/demo/$*.tape; \
	s=$$?; PANDO_RUNTIME_DIR=$$t/pando-state/run pando stop >/dev/null 2>&1; exit $$s

clean:
	rm -f pando
