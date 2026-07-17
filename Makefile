default: build

build:
	go build ./...

install:
	go install .

test:
	go test ./... -count=1

testacc:
	TF_ACC=1 go test ./internal/zonefile -v -count=1 -timeout 20m

docs:
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@v0.25.0 generate --provider-name hetznerzone

.PHONY: default build install test testacc docs
