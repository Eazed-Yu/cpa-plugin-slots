CGO_ENABLED := 1
export CGO_ENABLED
.PHONY: build check
build:
	go build -buildmode=c-shared -trimpath -ldflags='-s -w' -o dist/cpa-slots.so .
check:
	go vet ./...
	go test -race ./...
