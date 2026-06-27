BINARY=terraform-provider-slacksmiles
VERSION=0.1.0
OS_ARCH=$(shell go env GOOS)_$(shell go env GOARCH)

# Local plugin path used by Terraform CLI dev_overrides / local installs.
HOSTNAME=registry.terraform.io
NAMESPACE=taruntej-a
NAME=slacksmiles
PLUGIN_DIR=~/.terraform.d/plugins/$(HOSTNAME)/$(NAMESPACE)/$(NAME)/$(VERSION)/$(OS_ARCH)

.PHONY: build install vet test fmt clean

build:
	go build -o $(BINARY)

install: build
	mkdir -p $(PLUGIN_DIR)
	cp $(BINARY) $(PLUGIN_DIR)/$(BINARY)_v$(VERSION)

vet:
	go vet ./...

fmt:
	gofmt -s -w .

test:
	go test ./... -count=1

testacc:
	TF_ACC=1 go test ./... -count=1 -v -timeout 30m

clean:
	rm -f $(BINARY)
