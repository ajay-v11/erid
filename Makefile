.PHONY: test vet run build gen deploy web web-test

test:
	cd server && go test ./...

vet:
	cd server && go vet ./...

run:
	cd server && go run ./cmd/erid serve

build:
	cd server && go build -o ../bin/erid ./cmd/erid

# Regenerate Go types from api/openapi.yaml (the source of truth). Commit the result.
OAPI_CODEGEN = github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
gen:
	cd server && go run $(OAPI_CODEGEN) -config api/oapi-codegen.yaml ../api/openapi.yaml

# make deploy HOST=<tailscale name of the VM>
deploy:
	deploy/deploy.sh $(HOST)

# Build the web app and copy it into server/webui/dist, where `go build`
# embeds it. Only server/webui/dist/.keep is committed.
web:
	pnpm install --frozen-lockfile
	pnpm build
	find server/webui/dist -mindepth 1 ! -name .keep -exec rm -rf {} +
	cp -R web/dist/. server/webui/dist/

# Typecheck and unit-test the TypeScript packages.
web-test:
	pnpm -r typecheck
	pnpm -r test
