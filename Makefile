# Shortcuts for Linux, macOS and Git Bash. Windows PowerShell users: see the
# equivalent commands in README.md.

.PHONY: run catalog backend tui build test acceptance proto data scrape docker clean

run:            ## start the catalog and the backend in one process (quick local run)
	go run ./cmd/mangahub server start

catalog:        ## terminal 1: gRPC Catalog Service on :9092
	go run ./cmd/catalog

backend:        ## terminal 2: HTTP/WS :8080, TCP :9090, UDP :9091
	go run ./cmd/backend

tui:            ## terminal 3+: the tview client
	go run ./cmd/tui

build:          ## build every program into bin/
	go build -o bin/ ./cmd/...

test:
	go vet ./...
	go test ./...

acceptance:     ## every test with a PASS/FAIL report (test-report.txt), plus the CLI smoke test
	powershell -ExecutionPolicy Bypass -File scripts/run-tests.ps1

proto:          ## regenerate gen/mangahubpb (needs protoc, protoc-gen-go, protoc-gen-go-grpc)
	protoc -I proto --go_out=gen --go_opt=module=mangahub/gen \
		--go-grpc_out=gen --go-grpc_opt=module=mangahub/gen $(wildcard proto/*.proto)

data:           ## re-import 100 series from the MangaDex API
	go run ./cmd/mangadex-import -count 100 -out data/mangadex.json

scrape:         ## run the web scraping practice
	go run ./cmd/scrape-practice -pages 2

docker:         ## catalog and backend in containers; then run make tui
	docker compose up --build -d

clean:
	rm -rf bin mangahub.db* catalog.db*
