.PHONY: test vet run build deploy

test:
	cd server && go test ./...

vet:
	cd server && go vet ./...

run:
	cd server && go run ./cmd/erid serve

build:
	cd server && go build -o ../bin/erid ./cmd/erid

# make deploy HOST=<tailscale name of the VM>
deploy:
	deploy/deploy.sh $(HOST)
