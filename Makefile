BINARY_NAME=phi

GOCMD=go
GOBUILD=$(GOCMD) build
GOCLEAN=$(GOCMD) clean
GOTEST=$(GOCMD) test

BACKEND_DIR=backend
FRONTEND_DIR=web
CMD_DIR=$(BACKEND_DIR)/cmd/phi
DIST_DIR=dist
VER=local

prepare-be:
	@echo "Preparing backend..."
	cd $(BACKEND_DIR) && go mod tidy
	cd $(BACKEND_DIR) && go mod download

build-be:
	@echo "Building backend..."
	mkdir -p $(DIST_DIR)
	cd $(CMD_DIR) && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GOBUILD) -o ../../../$(DIST_DIR)/$(BINARY_NAME) -v
	cd ..

run-be:
	@echo "Running backend (local dev, no embed)..."
	cd $(CMD_DIR) && go run -tags localdev . $(ARGS)

backend-mocks:
	@echo "Generating mocks for backend..."
	cd $(BACKEND_DIR) && CGO_ENABLED=0 mockery

clean-be:
	@echo "Cleaning backend..."
	$(GOCLEAN)
	rm -rf $(DIST_DIR)

test-be:
	@echo "Running backend tests..."
	cd $(BACKEND_DIR) && CGO_ENABLED=0 $(GOTEST) -tags localdev -v ./...

test-fe:
	@echo "Running frontend tests..."
	cd $(FRONTEND_DIR) && yarn test

# Mutation testing over the pure-logic packages (property/unit tested). Requires
# gremlins on PATH: `go install github.com/go-gremlins/gremlins/cmd/gremlins@latest`.
# Config lives in backend/.gremlins.yaml. MUTATION_PKGS overrides the scanned packages.
MUTATION_PKGS ?= ./internal/core/kubernetes/... ./internal/core/metrics/... ./internal/infrastructure/prometheus/...
mutation-be:
	@echo "Running backend mutation testing..."
	cd $(BACKEND_DIR) && CGO_ENABLED=0 gremlins unleash $(MUTATION_PKGS)

test-be-coverage:
	@echo "Running backend tests with coverage..."
	cd $(BACKEND_DIR) && CGO_ENABLED=0 $(GOTEST) -tags localdev -v -coverprofile=coverage.out ./...
	cd $(BACKEND_DIR) && $(GOCMD) tool cover -html=coverage.out -o coverage.html

deps-be:
	@echo "Installing backend dependencies..."
	cd $(BACKEND_DIR) && $(GOCMD) mod download

deps-fe:
	@echo "Installing frontend dependencies..."
	cd $(FRONTEND_DIR) && yarn install --frozen-lockfile

build-fe:
	@echo "Building frontend..."
	# Blank URLs override a developer's web/.env, so the UI talks to the server it came from.
	cd $(FRONTEND_DIR) && VITE_URL= VITE_WS= VITE_VERSION="$(VER)" yarn build
	rm -rf $(BACKEND_DIR)/internal/api/http/frontend
	mkdir -p $(BACKEND_DIR)/internal/api/http/frontend
	cp -r $(FRONTEND_DIR)/dist/* $(BACKEND_DIR)/internal/api/http/frontend/
	cd ..

clean-fe:
	@echo "Cleaning frontend..."
	rm -rf $(FRONTEND_DIR)/dist
	rm -rf $(BACKEND_DIR)/internal/api/http/frontend

clean: clean-be clean-fe

swagger:
	@echo "Generating Swagger docs..."
	cd $(BACKEND_DIR) && $(GOCMD) run github.com/swaggo/swag/cmd/swag@$$($(GOCMD) list -m -f '{{.Version}}' github.com/swaggo/swag) init -g cmd/phi/main.go -o docs

build: deps-be deps-fe build-fe build-be

test: test-be test-fe


.PHONY: build-be run-be clean-be test-be test-fe mutation-be deps-be deps-fe build-fe clean-fe build clean test swagger
