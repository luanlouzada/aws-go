TOFU ?= tofu
GO ?= go
AWS_REGION ?= us-east-2
TOFU_STATE_KEY ?= aws-go-image-lab/terraform.tfstate

.PHONY: test security build fmt init remote-init validate plan deploy destroy clean

test:
	$(GO) test ./...
	$(GO) vet ./...
	node --check web/app.js

security:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@v1.6.0 ./...

build:
	mkdir -p build/api build/resize
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -tags lambda.norpc -trimpath -ldflags="-s -w" -o build/api/bootstrap ./cmd/api
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -tags lambda.norpc -trimpath -ldflags="-s -w" -o build/resize/bootstrap ./cmd/resize

fmt:
	gofmt -w cmd internal
	$(TOFU) -chdir=infra fmt -recursive

init:
	$(TOFU) -chdir=infra init -backend=false

remote-init:
	@test -n "$(TOFU_STATE_BUCKET)" || { echo "TOFU_STATE_BUCKET e obrigatorio para estado remoto"; exit 1; }
	$(TOFU) -chdir=infra init -reconfigure \
		-backend-config="bucket=$(TOFU_STATE_BUCKET)" \
		-backend-config="key=$(TOFU_STATE_KEY)" \
		-backend-config="region=$(AWS_REGION)" \
		-backend-config="encrypt=true" \
		-backend-config="use_lockfile=true"

validate: build init
	$(TOFU) -chdir=infra validate

plan: build remote-init
	$(TOFU) -chdir=infra plan -out=image-lab.tfplan

deploy: remote-init
	$(TOFU) -chdir=infra apply image-lab.tfplan

destroy: remote-init
	$(TOFU) -chdir=infra destroy

clean:
	rm -rf build
