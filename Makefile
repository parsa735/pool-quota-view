.PHONY: test build build-arm64 package

test:
	CGO_ENABLED=1 go test ./...

build:
	mkdir -p dist
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 GOAMD64=v1 CGO_CFLAGS="-march=x86-64" \
		go build -buildmode=c-shared -ldflags="-s -w" -o dist/pool-quota-view.so .
	rm -f dist/pool-quota-view.h pool-quota-view.h

build-arm64:
	mkdir -p dist
	CGO_ENABLED=1 GOOS=linux GOARCH=arm64 \
		go build -buildmode=c-shared -ldflags="-s -w" -o dist/pool-quota-view.so .
	rm -f dist/pool-quota-view.h pool-quota-view.h

package: build
	go run ./.github/scripts/package-release.go \
		-library dist/pool-quota-view.so \
		-archive dist/pool-quota-view_0.1.0_linux_amd64.zip \
		-checksum dist/pool-quota-view_0.1.0_linux_amd64.zip.sha256
