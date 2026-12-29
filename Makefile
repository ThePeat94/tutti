.DEFAULT_GOAL := help
.PHONY: help env up down logs backup demo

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
