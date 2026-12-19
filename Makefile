.PHONY: test vet run build gen deploy dev dev-pair dev-setup dev-erid dev-models dev-reset web web-test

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

# Local development: server + app on a separate database in .dev-data/.
dev:
	scripts/dev.sh

DEV_ENV = ERID_ORIGIN=http://localhost:5173 ERID_DATA_DIR=$(CURDIR)/.dev-data ERID_BACKUP_SECRETS_FILE=/dev/null ERID_MASTER_KEY_FILE=$(CURDIR)/.dev-data/master.key

# make dev-pair CODE=K7Q-4M2   approve the browser showing that code (local only)
dev-pair:
	cd server && $(DEV_ENV) go run ./cmd/erid auth add-device $(CODE)

# print a one-time setup code for the local app
dev-setup:
	cd server && $(DEV_ENV) go run ./cmd/erid auth setup

# any other command against the local database, e.g. make dev-erid ARGS="auth devices"
dev-erid:
	cd server && $(DEV_ENV) go run ./cmd/erid $(ARGS)

# AI providers (keys from this shell's env), catalogue, defaults, budget, rate
dev-models:
	deploy/seed-models.sh --dev

# wipe the local database and photos (start over)
dev-reset:
	rm -rf .dev-data
