-include .env
export INBOX_AT_HOME_CLIENT_ID INBOX_AT_HOME_CLIENT_SECRET

MODULE := $(shell go list -m)
LDFLAGS := -X '$(MODULE)/cmd.defaultClientID=$(INBOX_AT_HOME_CLIENT_ID)' \
		   -X '$(MODULE)/cmd.defaultClientSecret=$(INBOX_AT_HOME_CLIENT_SECRET)'

.PHONY: build

build:
	go build -ldflags "$(LDFLAGS)" .

# make run ARGS="sync filters.yaml"
run:
	go run -ldflags "$(LDFLAGS)" . $(ARGS)
