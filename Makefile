app ?= daily-news-feed
# Default to the machine running make. Override with os=linux arch=amd64.
os ?= $(shell go env GOOS)
arch ?= $(shell go env GOARCH)
LDFLAGS := -s -w

# Plain name for a native build, <app>-<os>-<arch> when os or arch is given.
ifeq ($(origin os)$(origin arch),filefile)
out := $(app)
else
out := $(app)-$(os)-$(arch)
endif

clean:
	@-rm position.yaml
	@-rm -f $(app) $(app)-*-*

# make build app=<name> [os=linux|darwin|windows] [arch=amd64|arm64]
build:
	GOOS=$(os) GOARCH=$(arch) go build -ldflags "$(LDFLAGS)" -o $(out)

# Both release binaries.
build-all:
	$(MAKE) build os=darwin arch=arm64
	$(MAKE) build os=linux arch=amd64
