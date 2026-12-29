.DEFAULT_GOAL := help
.PHONY: help env up down logs backup demo db dev dev-spotify dev-server dev-web install check check-server check-web e2e format

DEV_DB := postgres://tutti:tutti@127.0.0.1:5439/tutti?sslmode=disable

help: ## Show this overview
	@awk -F ':.*## ' '/^##@/ { printf "\n%s\n", substr($$0, 5) } /^[a-z0-9-]+:.*## / { printf "  make %-9s %s\n", $$1, $$2 }' Makefile

##@ Host

env: ## Create .env with random secrets
	@test ! -e .env || { echo ".env exists already"; exit 1; }
	@umask 077; sed -e "s/^APP_SECRET=$$/APP_SECRET=$$(openssl rand -hex 32)/" \
		-e "s/^POSTGRES_PASSWORD=$$/POSTGRES_PASSWORD=$$(openssl rand -hex 24)/" .env.example > .env
	@echo "Created .env. Add SPOTIFY_CLIENT_ID and SPOTIFY_CLIENT_SECRET, then run make up."

up: ## Build and start Tutti
	docker compose up -d --build --wait

down: ## Stop Tutti and keep the data
	docker compose down

logs: ## Follow the log
	docker compose logs -f app

backup: ## Save the database to backups/
	@umask 077; mkdir -p backups; file="backups/tutti-$$(date +%Y-%m-%d-%H%M%S).dump"; \
		docker compose exec -T db pg_dump -U tutti -Fc tutti > "$$file.part" && mv "$$file.part" "$$file" && echo "Saved $$file"

demo: ## Try Tutti with a simulated Spotify: http://127.0.0.1:8080
	docker compose -f compose.demo.yaml up --build

##@ Develop

install: ## Install the packages of the web app
	cd frontend && npm ci

dev: db ## Start everything with live reload: http://127.0.0.1:5173
	@$(MAKE) -j3 dev-spotify dev-server dev-web

db:
	docker compose -f compose.dev.yaml up -d --wait

dev-spotify:
	cd backend && go run ./cmd/fakespotify

dev-server:
	cd backend && PUBLIC_URL=http://127.0.0.1:5173 DATABASE_URL="$(DEV_DB)" \
		APP_SECRET=only-for-development-only-for-development SPOTIFY_CLIENT_ID=dev SPOTIFY_CLIENT_SECRET=dev \
		SPOTIFY_ACCOUNTS_URL=http://127.0.0.1:8090 SPOTIFY_API_URL=http://127.0.0.1:8090/v1 \
		go run ./cmd/server

dev-web:
	cd frontend && npm run dev

check: check-server check-web ## Check style, types and unit tests

check-server: db
	cd backend && test -z "$$(gofmt -l .)" && go vet ./... && TEST_DATABASE_URL="$(DEV_DB)" go test -race ./...

check-web:
	cd frontend && npm run check

e2e: db ## Run the browser tests
	cd frontend && npm run build && npm run e2e

format: ## Format the code
	cd backend && gofmt -w .
	cd frontend && npm run format
