SHELL := /bin/sh
export GOSUMDB ?= sum.golang.org
APP := dist/yyTavern.app
BIN := $(APP)/Contents/MacOS
WORKSPACE := ../src-tauri/Cargo.toml
HELPER := ../src-tauri/target/release/yy-history

.PHONY: app history check

history:
	cargo build --manifest-path $(WORKSPACE) --locked --release -p yy-history

app: history
	mkdir -p $(BIN)
	cp Info.plist $(APP)/Contents/Info.plist
	cp $(HELPER) $(BIN)/
	go build -trimpath -o $(BIN)/yyTavern .
	codesign --force --sign - $(BIN)/yy-history
	codesign --force --sign - $(APP)
	codesign --verify --deep --strict $(APP)

check: history
	go vet ./...
	go test -count=1 ./...
