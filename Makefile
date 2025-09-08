.PHONY: help build up down logs clean test seed

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-15s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build all services
	docker-compose build

up: ## Start all services
	docker-compose up -d

down: ## Stop all services
	docker-compose down

logs: ## Show logs for all services
	docker-compose logs -f

logs-api: ## Show logs for API service
	docker-compose logs -f api

logs-ingestor: ## Show logs for ingestor service
	docker-compose logs -f ingestor

logs-watcher: ## Show logs for watcher service
	docker-compose logs -f watcher

clean: ## Clean up containers and volumes
	docker-compose down -v --remove-orphans
	docker system prune -f

test: ## Run tests
	go test ./...

seed: ## Seed mempool with test transactions (requires anvil running)
	cd scripts && node seed-transactions.js

generate-graphql: ## Generate GraphQL code
	./scripts/generate-graphql.sh

dev-setup: ## Setup development environment
	@echo "Setting up development environment..."
	@echo "1. Start anvil: anvil --block-time 5"
	@echo "2. Run: make up"
	@echo "3. Run: make seed"
	@echo "4. Open: http://localhost:3001"

status: ## Show status of all services
	docker-compose ps
