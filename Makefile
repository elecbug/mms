.PHONY: run test check fmt browser-test docs-check docs-examples docs-protocol docs-preview docs-browser-test docs-manual docs-manual-test docker-up docker-down docker-build clean

run:
	go run ./cmd/server

test:
	go test ./...
	bash tests/cloudrun.sh

check:
	go vet ./...
	go test -race -count=1 ./...
	bash -n mms-cloudrun.sh
	bash tests/cloudrun.sh
	git diff --check

browser-test:
	node tests/browser.cjs

docs-check:
	python3 tests/docs.py
	python3 -B tests/test_request_windows.py

docs-examples:
	go test -tags=mmsdocs -count=1 -v -run '^TestDocumented' ./internal/game ./internal/account

docs-protocol:
	go test -tags=mmsdocs -count=1 -v -run '^TestDocumentedProtocol$$' ./internal/transport

docs-preview:
	python3 docs/tools/preview.py

docs-browser-test:
	node tests/docs-browser.cjs

docs-manual:
	python3 -B docs/tools/manual.py $(if $(filter 1,$(MMS_DIAGRAMS)),--diagrams)

docs-manual-test:
	node tests/manual.cjs

fmt:
	gofmt -w cmd internal web

docker-build:
	docker compose build

docker-up:
	docker compose up --build

docker-down:
	docker compose down

clean:
	rm -f multiminesweeper
