.PHONY: run test check fmt browser-test docs-check docker-up docker-down docker-build clean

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
