# Shortcuts for Linux, macOS and Git Bash. Windows PowerShell users: see the
# equivalent commands in README.md.

.PHONY: run build test acceptance proto data scrape docker clean

run:            ## start every server in one process
	go run ./cmd/mangahub server start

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

docker:
	docker compose up --build

clean:
	rm -rf bin mangahub.db mangahub.db-wal mangahub.db-shm
