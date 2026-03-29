VERSION := 0.1.0
LDFLAGS := -s -w -X main.version=$(VERSION)

DEPLOY_HOST ?= user@host
DEPLOY_PATH ?= /usr/local/bin

.PHONY: build build-arm64 test clean install deploy

build:
	go build -ldflags "$(LDFLAGS)" -o dlsh .

build-arm64:
	GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o dlsh-arm64 .

test:
	go test ./...

clean:
	rm -f dlsh dlsh-arm64

install: build
	cp dlsh /usr/local/bin/

deploy: build-arm64
	scp dlsh-arm64 $(DEPLOY_HOST):$(DEPLOY_PATH)/dlsh
