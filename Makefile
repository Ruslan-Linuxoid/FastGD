DC   := docker compose
DRUN := $(DC) run --rm -T -u "$$(id -u):$$(id -g)" dev

VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null || echo dev)

TESTFLAGS ?=
E2EFLAGS  ?=

.PHONY: image build build-hooks test e2e

image:
	$(DC) build --quiet dev

build: image ## bin/fastgd, a static binary
	$(DRUN) env CGO_ENABLED=0 go build -trimpath -ldflags '-s -w -X main.version=$(VERSION)' -o bin/fastgd ./cmd/fastgd

build-hooks: image
	$(DRUN) env CGO_ENABLED=0 go build -trimpath -ldflags '-s -w -X main.version=$(VERSION)' -tags testhooks \
		-o bin/fastgd-hooks ./cmd/fastgd

test: image ## the tests of every package, with -race, and with the hooks of the tests where they ask for them
	$(DRUN) sh -c '\
		h=$$(go list $$(grep -rlx "//go:build testhooks" --include="*_test.go" cmd internal | xargs -r dirname \
			| sort -u | sed "s|^|./|")); \
		go test -race -tags testhooks -timeout 30m $(TESTFLAGS) $$h; a=$$?; \
		go test -race -timeout 30m $(TESTFLAGS) $$(go list ./... | grep -vxF "$$h"); b=$$?; \
		[ $$a = 0 ] && [ $$b = 0 ]'

HOOKED := needs the hooks of tests, which a release reads none of:
SKIPS := TestTheDaemonOfATestWritesItsLogToTheFolderOfTheRun TestTheQuitOfTheCanaryReachesDaemonsAndTests

e2e: build build-hooks ## the daemon with a real FUSE mount against an emulator of Drive
	$(DRUN) go test -c -tags e2e -o bin/e2e.test ./e2e
	$(DC) run --rm -T e2e sh -c '\
		FASTGD_E2E_RELEASE=1 bin/e2e.test -test.timeout 60m $(E2EFLAGS) -test.v=test2json >/tmp/one; s=$$?; cat /tmp/one; \
		[ $$s = 0 ] || exit $$s; \
		run=$$(grep -o "$(HOOKED) Test[A-Za-z0-9_]*" /tmp/one | sed "s/.*: //" | sort -u | paste -sd "|" -); \
		for n in $$(grep -o -- "--- SKIP: Test[A-Za-z0-9_]*" /tmp/one | sed "s/.*: //" | sort -u); do \
			echo "$$run $(SKIPS)" | tr "| " "\n\n" | grep -qx "$$n" || \
			{ echo "e2e: $$n skipped on bin/fastgd for no hook and is not of SKIPS"; exit 1; }; done; \
		[ -n "$$run" ] || exit 0; \
		FASTGD_E2E_RELEASE=1 FASTGD_BIN=/src/bin/fastgd-hooks FASTGD_HOOKS=1 \
			bin/e2e.test -test.timeout 60m $(E2EFLAGS) -test.v=test2json -test.run "^($$run)$$" >/tmp/two; \
		s=$$?; cat /tmp/two; [ $$s = 0 ] || exit $$s; \
		for n in $$(echo "$$run" | tr "|" " "); do grep -q -- "--- PASS: $$n " /tmp/two || \
			{ echo "e2e: $$n skipped for the hooks of tests and did not pass on bin/fastgd-hooks"; exit 1; }; done'
