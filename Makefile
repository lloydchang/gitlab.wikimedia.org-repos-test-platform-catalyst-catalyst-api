.PHONY: test
SHELL := /bin/bash
VERSION = $(shell cat VERSION)
PACKAGE := gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api

GO_LDFLAGS = \
  "-X '$(PACKAGE)/meta.Version=$(VERSION)'"

test:
	go list -f '{{range .GoFiles}}{{printf "%s/%s\n" $$.Dir .}}{{end}}{{range .XTestGoFiles}}{{printf "%s/%s\n" $$.Dir .}}{{end}}' ./... | while read f; do gofmt -e -d "$$f"; done

download:
	go mod download

build:
	go build -v -ldflags=$(GO_LDFLAGS)
