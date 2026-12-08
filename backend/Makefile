.PHONY: run build arm64 test tidy front

run:
	go run ./cmd/server

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/monticlass ./cmd/server

arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o bin/monticlass-arm64 ./cmd/server

test:
	go test ./...

tidy:
	go mod tidy

front:
	cd ../frontend && pnpm install && pnpm build
