# Release tarballs for workerkit, no goreleaser. Nothing here publishes anything.
#   make dist VERSION=0.1.0   ->   dist/workerkit_0.1.0_<os>_<arch>.tar.gz + dist/checksums.txt
VERSION ?= dev
PLATFORMS ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: dist test clean
test:
	go test ./...

dist:
	rm -rf dist && mkdir -p dist
	@for p in $(PLATFORMS); do \
	  os=$${p%/*}; arch=$${p#*/}; d=dist/stage/workerkit_$(VERSION)_$${os}_$${arch}; \
	  mkdir -p $$d && cp LICENSE $$d/ && \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $$d/workerkit ./cmd/workerkit && \
	  tar -C $$d -czf dist/workerkit_$(VERSION)_$${os}_$${arch}.tar.gz workerkit LICENSE || exit 1; \
	done
	rm -rf dist/stage
	cd dist && (sha256sum *.tar.gz 2>/dev/null || shasum -a 256 *.tar.gz) > checksums.txt

clean:
	rm -rf dist
