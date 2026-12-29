# Mark8ly — top-level dev commands.
#
# Conventions:
#   - All commands are runnable from the repo root.
#   - migrate-*/seed targets run against services/marketplace-api and read DATABASE_URL.
#   - Local stack lives in infra/dev/docker-compose.yml.

# docker compose auto-merges docker-compose.override.yml ONLY when no -f is
# passed. We pass -f, so the override must be listed explicitly or it is
# silently inert — see #858. wildcard yields nothing when the file is absent,
# so this stays correct on a machine that has no override.
COMPOSE_OVERRIDE := $(wildcard infra/dev/docker-compose.override.yml)
COMPOSE := docker compose -f infra/dev/docker-compose.yml $(if $(COMPOSE_OVERRIDE),-f $(COMPOSE_OVERRIDE),) --project-directory infra/dev

.PHONY: help dev dev-min dev-down dev-logs dev-clean build test test-unit test-int cover lint check-types e2e \
        migrate-up migrate-down migrate-version migrate-new seed go-tidy go-build clean

help:
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## Bring up the local stack (postgres, cognito-local, marketplace-api) in the foreground
	$(COMPOSE) up --build

dev-min: ## Same stack, detached (for CI and scripts); needs no cloud credentials
	$(COMPOSE) up -d --build

dev-down: ## Stop the local stack
	$(COMPOSE) down

dev-clean: ## Stop and remove volumes (wipes Postgres data)
	$(COMPOSE) down -v

dev-logs: ## Tail container logs
	$(COMPOSE) logs -f

build: ## Turborepo build of every workspace
	npx turbo run build

test: test-unit ## Run all unit tests (alias for test-unit)

test-unit: ## Run unit tests across every Go service and TS workspace
	@echo "▶ platformauth"
	@cd packages/platformauth && go test ./...
	@# marketplace-api was missing here while the target's own help text claimed
	@# "every Go service" (#446). CI covered it, so nothing was unverified — but
	@# it meant the untagged guards in this service, including the test-int
	@# coverage guard below, could not go red on a developer's machine. A guard
	@# nobody sees locally is only half a guard.
	@echo "▶ onboard"
	@cd packages/onboard && go test ./...
	@echo "▶ marketplace-api"
	@cd services/marketplace-api && go test ./...
	@echo "▶ turbo (TS workspaces)"
	@npx turbo run test

test-int: ## Run integration tests against the running `make dev` stack
	@echo "▶ marketplace-api integration"
	@# -p 1: these share one local Postgres, and parallel package execution
	@# exhausts its connection limit ("sorry, too many clients already").
	@#
	@# This list covers EVERY package in the service that has integration tests.
	@# It is hand-maintained but not hand-audited: the untagged unit test
	@# TestEveryIntegrationPackageIsInTheTestIntTarget (services/marketplace-api/
	@# testint_coverage_test.go) parses this target and fails on any package
	@# carrying a `//go:build integration` file that is missing from it. Add a
	@# package here and `go test ./...` goes green; forget to, and it goes red.
	@#
	@# It was not always complete. 32 of 60 integration packages — more than
	@# half — were absent, and four defects (#397, #398, #399, #446) survived in
	@# them because the test that caught each one had never been executed. The
	@# earlier text here justified the omissions with schema drift
	@# (products.vendor_id, a nil-Repo panic in whitelabel/lifecycle, an apikeys
	@# varchar(60) overflow); those causes were fixed by #403, #318 and #395, and
	@# the exclusions simply outlived their reasons. That is the failure mode the
	@# guard above now prevents: a stale justification cannot keep a package dark,
	@# because the guard checks the list, not the prose.
	@#
	@# ./internal/subscription is deliberately NOT ./internal/subscription/... —
	@# its siblings are listed individually so adding one is a visible decision.
	@# Whole list is green and takes ~5 minutes (4m54s, measured 2026-08-29).
	@cd services/marketplace-api && \
	  TEST_DATABASE_URL='postgres://dev:dev@localhost:5432/marketplace_db?sslmode=disable' \
	  go test -tags=integration -p 1 \
	    . \
	    ./cmd/authz-import/... \
	    ./cmd/backfill-email/... \
	    ./cmd/backfill-media-bytes/... \
	    ./cmd/backfill-trial-start/... \
	    ./cmd/carrier-secrets-backfill/... \
	    ./cmd/link-user/... \
	    ./internal/apikeys/... \
	    ./internal/arbitrage/... \
	    ./internal/attestation/... \
	    ./internal/audit/... \
	    ./internal/auth/... \
	    ./internal/authz/... \
	    ./internal/billing/appaddon/... \
	    ./internal/billing/attestations/... \
	    ./internal/billing/consolepromo/... \
	    ./internal/billing/dispatch/... \
	    ./internal/billing/migration/... \
	    ./internal/billing/tax/... \
	    ./internal/billing/tenantdiscount/... \
	    ./internal/billing/trial/... \
	    ./internal/branding/... \
	    ./internal/breakglass/... \
	    ./internal/campaign/... \
	    ./internal/campaignbudget/... \
	    ./internal/carriersecrets/... \
	    ./internal/category/... \
	    ./internal/assistedonboarding/... \
	    ./internal/aisetup/... \
	    ./internal/csvjob/... \
	    ./internal/coupon/... \
	    ./internal/customer/... \
	    ./internal/customererasure/... \
	    ./internal/email/... \
	    ./internal/emailevents/... \
	    ./internal/emailtemplates/... \
	    ./internal/emaillog/... \
	    ./internal/giftcard/... \
	    ./internal/delivery/... \
	    ./internal/domain/... \
	    ./internal/handlers/admin/... \
	    ./internal/handlers/internalsvc/... \
	    ./internal/handlers/platformadmin/... \
	    ./internal/handlers/storefront/... \
	    ./internal/handlers/webhooks/... \
	    ./internal/idempotency/... \
	    ./internal/inbox/... \
	    ./internal/instore/... \
	    ./internal/journal/... \
	    ./internal/ratelimit/... \
	    ./internal/maintenance/... \
	    ./internal/merchantmail/... \
	    ./internal/notification/... \
	    ./internal/order/... \
	    ./internal/orderdoc/... \
	    ./internal/orderrefund/... \
	    ./internal/outbox/... \
	    ./internal/page/... \
	    ./internal/payment/... \
	    ./internal/personalisationupload/... \
	    ./internal/product/... \
	    ./internal/promo/... \
	    ./internal/reconciliation/... \
	    ./internal/shipping/... \
	    ./internal/country/... \
	    ./internal/shippingconnect/... \
	    ./internal/signup/... \
	    ./internal/stockhold/... \
	    ./internal/storeidentity/... \
	    ./internal/stores/... \
	    ./internal/subscription \
	    ./internal/subscription/cancel/... \
	    ./internal/subscription/dunning/... \
	    ./internal/subscription/harddelete/... \
	    ./internal/subscription/lifecycle/... \
	    ./internal/subscription/planchange/... \
	    ./internal/subscription/readonly/... \
	    ./internal/subscription/statemachine/... \
	    ./internal/tax/... \
	    ./internal/tenantpurge/... \
	    ./internal/ticket/... \
	    ./internal/vendor/... \
	    ./internal/warehouse/... \
	    ./internal/watermark/... \
	    ./internal/webhook/... \
	    ./internal/webhookevents/... \
	    ./internal/webhookprune/... \
	    ./internal/whitelabel/lifecycle/... \
	    ./internal/wishlist/... \
	    ./pkg/testdb/... \
	    ./tests/integration/...
	@echo "▶ marketplace-api platform integration (the former platform-api, in the platform schema)"
	@cd services/marketplace-api && \
	  DATABASE_URL='postgres://dev:dev@localhost:5432/marketplace_db?sslmode=disable' go run ./cmd/platform-migrate up && \
	  DATABASE_URL='postgres://dev:dev@localhost:5432/marketplace_db?sslmode=disable' go run ./cmd/platform-seed && \
	  TEST_DATABASE_URL='postgres://dev:dev@localhost:5432/marketplace_db?sslmode=disable&search_path=platform' \
	  go test -tags=integration -p 1 \
	    ./internal/platform/...
	@# A green suite is not the same as a clean database. testdb.NewDB
	@# truncates only the tables a test names, so one that raw-INSERTs
	@# elsewhere leaves rows for whatever package runs next — which is how
	@# #401's phantom failures happened, packages passing or failing on run
	@# order alone. #446's promo fixture and #436's per-store sequences were
	@# both this, and both were found by accident. This makes the next one
	@# loud, at the only point the invariant can be checked: after every
	@# package has run.
	@echo "▶ marketplace-api leak check"
	@cd services/marketplace-api && \
	  TEST_DATABASE_URL='postgres://dev:dev@localhost:5432/marketplace_db?sslmode=disable' \
	  go run ./cmd/testdb-leakcheck

cover: ## Coverage report for the Go modules
	@cd services/marketplace-api && go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -5
	@cd packages/platformauth && go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out | tail -5

lint: ## Run all linters
	npx turbo run lint

check-types: ## TypeScript type-checking
	npx turbo run check-types

e2e: ## Playwright e2e suite (Phase G)
	cd apps/onboarding && npm run test:e2e

# --- Go service helpers ----------------------------------------------------

migrate-up: ## Apply pending marketplace-api migrations (DATABASE_URL)
	cd services/marketplace-api && go run ./cmd/migrate up

migrate-down: ## Roll back 1 marketplace-api migration (DATABASE_URL)
	cd services/marketplace-api && go run ./cmd/migrate down 1

migrate-version: ## Print the marketplace-api schema version (DATABASE_URL)
	cd services/marketplace-api && go run ./cmd/migrate version

migrate-new: ## NAME=<slug> scaffold a new marketplace-api migration pair
	@test -n "$(NAME)" || (echo "NAME=<slug> required" && exit 1)
	@cd services/marketplace-api/migrations && \
	  N=$$(printf "%06d" $$(( 10#$$(ls *.up.sql | sort | tail -1 | cut -d_ -f1) + 1 ))); \
	  touch $${N}_$(NAME).up.sql $${N}_$(NAME).down.sql && \
	  echo "created $${N}_$(NAME).{up,down}.sql"

seed: ## Load platform reference data (countries, currencies...) (DATABASE_URL)
	cd services/marketplace-api && go run ./cmd/platform-seed

go-tidy: ## go mod tidy in every Go module
	cd services/marketplace-api && go mod tidy
	cd packages/platformauth && go mod tidy

go-build: ## go build every Go module (no Docker)
	cd services/marketplace-api && go build ./...
	cd packages/platformauth && go build ./...

clean: ## Remove all build artifacts
	rm -rf services/*/bin
	rm -rf apps/*/.next apps/*/dist
	rm -rf node_modules

.PHONY: cli-build cli-check cli-smoke cli-browser-test
cli-build: ## Build the local Mark8ly CLI
	cd cli && GOWORK=off go build -ldflags "-X github.com/mark8ly/cli/internal/command.revision=$(shell git describe --always --dirty --abbrev=40)" -o bin/mark8ly ./cmd/mark8ly

cli-check: ## Check CLI race tests, vet and build (and the shared onboard package it uses)
	cd packages/onboard && GOWORK=off go test -race ./... && GOWORK=off go vet ./...
	cd cli && GOWORK=off go test -race ./...
	cd cli && GOWORK=off go vet ./...
	cd cli && GOWORK=off go build ./...

cli-smoke: cli-build ## Exercise the compiled CLI and browser encryption protocol
	cd cli && MARK8LY_CLI_BINARY="$(CURDIR)/cli/bin/mark8ly" GOWORK=off go test -race -count=1 ./tests

cli-browser-test: cli-build ## Exercise browser login against isolated local fixtures
	npx playwright test --config apps/admin/playwright.cli.config.ts

CLI_INSTALL_DIR ?= $(HOME)/.local/bin
.PHONY: cli-install cli-contract-check
cli-install: cli-build ## Install the CLI for the current user
	mkdir -p "$(CLI_INSTALL_DIR)"
	install -m 755 cli/bin/mark8ly "$(CLI_INSTALL_DIR)/mark8ly"

cli-contract-check: ## Verify CLI parameter docs against the backend DTOs
	python3 scripts/cli-contract/generate.py --check
