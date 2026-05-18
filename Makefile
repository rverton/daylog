BINARY := dl

.PHONY: build install uninstall clean

build:
	go build -o $(BINARY) .

install:
	go install .

uninstall:
	rm -f "$$(go env GOBIN)/$(BINARY)"
	rm -f "$$(go env GOPATH)/bin/$(BINARY)"

clean:
	rm -f "$(BINARY)"
