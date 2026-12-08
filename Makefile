.PHONY: setup test test-go test-ui test-e2e build migrate run stop
NPM := npm
ifeq ($(OS),Windows_NT)
NPM := npm.cmd
endif

setup:
	node scripts/setup-env.mjs
	cd fruitbar-ui && $(NPM) ci

test: test-go test-ui

test-go:
	go vet -mod=mod ./...
	go test -mod=mod ./...

test-ui:
	cd fruitbar-ui && $(NPM) test

test-e2e:
	cd fruitbar-ui && $(NPM) run test:e2e

build:
	go build -mod=mod ./cmd/...
	cd fruitbar-ui && $(NPM) run build

migrate:
	docker compose run --build --rm migrate

run:
	docker compose up --build -d --wait

stop:
	docker compose down
