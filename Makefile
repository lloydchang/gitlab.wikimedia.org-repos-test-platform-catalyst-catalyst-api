.PHONY: test
test:
	go list -f '{{range .GoFiles}}{{printf "%s/%s\n" $$.Dir .}}{{end}}{{range .XTestGoFiles}}{{printf "%s/%s\n" $$.Dir .}}{{end}}' ./... | while read f; do gofmt -e -d "$$f"; done