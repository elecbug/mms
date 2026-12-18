.PHONY: run test check fmt browser-test docker-up docker-down docker-build clean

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
