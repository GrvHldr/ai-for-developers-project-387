# Application lifecycle commands for the Call Booking Calendar project.
# Run `make help` to list available targets.

.DEFAULT_GOAL := help
.PHONY: help install dev dev-backend dev-frontend generate generate-api generate-backend generate-frontend lint lint-backend lint-go-mod-tidy lint-frontend lint-typecheck test test-backend test-frontend test-e2e check check-commits verify-generated secrets govulncheck osv build docker-build

help: ## Show available commands
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "\033[36m%-18s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

install: ## Install dependencies for all parts of the project
	npm ci
	cd api && npm ci
	cd backend && go mod download
	cd frontend && npm ci

dev: ## Run backend and frontend dev servers together
	$(MAKE) -j2 dev-backend dev-frontend

dev-backend: ## Run the backend dev server on :8080
	cd backend && go run ./cmd/server

dev-frontend: ## Run the frontend dev server on :5173
	cd frontend && npm run dev

generate: generate-api generate-backend generate-frontend ## Regenerate all API artifacts (OpenAPI, Go stubs, TS SDK)

verify-generated: ## Fail if generated artifacts differ from the committed ones
	$(MAKE) generate
	@git diff --exit-code -- api/openapi.yaml backend/internal/httpapi/gen frontend/src/api \
		|| (echo "Generated artifacts are out of date. Run 'make generate' and commit the result." && exit 1) \
		&& test -z "$$(git status --porcelain -- api/openapi.yaml backend/internal/httpapi/gen frontend/src/api)"

generate-api: ## Compile the TypeSpec contract into an OpenAPI specification
	cd api && npm run generate

generate-backend: ## Generate Go server stubs from the OpenAPI specification
	cd backend && go tool oapi-codegen -config=oapi-codegen.yaml ../api/openapi.yaml

generate-frontend: ## Generate the TypeScript SDK from the OpenAPI specification
	cd frontend && npm run generate:api

lint: lint-backend lint-go-mod-tidy lint-frontend lint-typecheck ## Run all linters

lint-backend: ## Lint the backend with golangci-lint
	cd backend && golangci-lint run ./...

lint-go-mod-tidy: ## Fail if go.mod or go.sum are not tidy
	cd backend && go mod tidy -diff

lint-frontend: ## Lint the frontend with oxlint
	cd frontend && npm run lint

lint-typecheck: ## Type-check the frontend with tsc (strictness of the existing tsconfig)
	cd frontend && npm run typecheck

test: test-backend test-frontend ## Run backend and frontend tests

test-backend: ## Run backend tests
	cd backend && go test ./...

test-frontend: ## Run frontend tests
	cd frontend && npm run test

test-e2e: ## Run browser E2E tests against live backend and frontend servers
	cd frontend && npm run test:e2e

check: lint test test-e2e check-commits secrets govulncheck osv typos agnix jactionlint ## Run all checks (lint, tests, e2e, secrets, vulnerabilities)

check-commits: ## Check that commits since the quality-gates-start tag follow Conventional Commits
	npx --no-install commitlint --from quality-gates-start --to HEAD

secrets: ## Scan the working tree and git history for committed secrets
	mise exec -- betterleaks fs . --config betterleaks.toml
	mise exec -- betterleaks git . --config betterleaks.toml

govulncheck: ## Check Go dependencies for known vulnerabilities in code that is actually called
	cd backend && mise exec -- govulncheck ./...

osv: ## Check npm lockfiles for known vulnerabilities
	mise exec -- osv-scanner scan --lockfile api/package-lock.json --lockfile frontend/package-lock.json

typos: ## Spell-check source and docs
	mise exec -- typos --format brief .

agnix: ## Lint agent instruction files (AGENTS.md)
	npx --no-install agnix AGENTS.md

jactionlint: ## Lint GitHub Actions workflows
	mise exec -- jactionlint .github/workflows/*.yml

build: ## Build production artifacts
	cd backend && go build -o bin/server ./cmd/server
	cd frontend && npm run build

docker-build: ## Build the production Docker image tagged with the app version
	docker build -t call-booking-calendar:$$(cat version.txt) .
