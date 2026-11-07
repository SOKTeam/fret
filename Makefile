# Fret - tâches de développement. `make help` liste les cibles.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
BIN     := bin/fret

.DEFAULT_GOAL := help

.PHONY: help
help: ## Affiche cette aide
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[1m%-12s\033[0m %s\n", $$1, $$2}'

web/node_modules: web/package-lock.json
	cd web && npm ci
	@touch web/node_modules

.PHONY: web
web: web/node_modules ## Compile l'interface (web/build)
	cd web && npm run build

.PHONY: build
build: web ## Compile le binaire complet dans bin/fret
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/fret

.PHONY: run
run: build ## Compile puis lance Fret (données dans ./data, entrepôt ./downloads)
	./$(BIN) serve

.PHONY: dev-api
dev-api: ## Lance l'API en développement (à combiner avec dev-web)
	FRET_DEV_CORS=http://localhost:5173 FRET_LOG_LEVEL=debug go run ./cmd/fret serve

.PHONY: dev-web
dev-web: web/node_modules ## Lance l'interface avec rechargement à chaud sur :5173
	cd web && npm run dev

.PHONY: test
test: ## Lance les tests Go
	go test -race ./cmd/... ./internal/...

.PHONY: lint
lint: web/node_modules ## Vérifie le code Go et l'interface
	golangci-lint run
	cd web && npm run check && npm run lint

.PHONY: fmt
fmt: web/node_modules ## Formate le code Go et l'interface
	golangci-lint fmt
	cd web && npm run format

.PHONY: sqlc
sqlc: ## Régénère le code d'accès à la base depuis internal/store/queries
	sqlc generate

.PHONY: docker
docker: ## Construit l'image Docker locale fret:dev
	docker build --build-arg VERSION=$(VERSION) -t fret:dev .

.PHONY: clean
clean: ## Supprime les fichiers compilés
	rm -rf bin web/.svelte-kit
	find web/build -mindepth 1 ! -name .gitkeep -delete 2>/dev/null || true
