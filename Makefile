.PHONY: help build up down restart logs clean dev prod backend frontend test install

# Default target
help:
	@echo "Available commands:"
	@echo "  make build      - Build all Docker images"
	@echo "  make up         - Start services in development mode"
	@echo "  make down       - Stop all services"
	@echo "  make restart    - Restart all services"
	@echo "  make logs       - View logs from all services"
	@echo "  make clean      - Clean up containers, volumes, and images"
	@echo "  make dev        - Start development environment"
	@echo "  make prod       - Start production environment"
	@echo "  make backend    - Build and run only backend"
	@echo "  make frontend   - Build and run only frontend"
	@echo "  make test       - Run tests"
	@echo "  make install    - Install dependencies locally"

# Build all images
build:
	docker compose build

# Start development environment
up:
	docker compose up -d

# Start development with logs
dev:
	docker compose up

# Start production environment
prod:
	docker compose --profile production up -d

# Stop all services
down:
	docker compose down

# Restart all services
restart: down up

# View logs
logs:
	docker compose logs -f

# View backend logs
logs-backend:
	docker compose logs -f backend

# View frontend logs
logs-frontend:
	docker compose logs -f frontend

# Clean up everything
clean:
	docker compose down -v --remove-orphans
	docker system prune -f

# Deep clean (including images)
clean-all:
	docker compose down -v --remove-orphans --rmi all
	docker system prune -af

# Build and run backend only
backend:
	docker compose up -d backend

# Build and run frontend only
frontend:
	docker compose up -d frontend

# Rebuild and restart services
rebuild:
	docker compose down
	docker compose build --no-cache
	docker compose up -d

# Install Go dependencies
install-backend:
	go mod download
	go mod tidy

# Install frontend dependencies
install-frontend:
	cd front-end && npm install

# Install all dependencies locally
install: install-backend install-frontend

# Run backend locally (without Docker)
run-backend:
	go run cmd/api/main.go

# Run frontend locally (without Docker)
run-frontend:
	cd front-end && npm run dev

# Build backend binary
build-backend:
	CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o api-server ./cmd/api

# Build frontend for production
build-frontend:
	cd front-end && npm run build

# Check backend status
status:
	docker compose ps

# Enter backend container shell
shell-backend:
	docker compose exec backend sh

# Enter frontend container shell
shell-frontend:
	docker compose exec frontend sh

# Run tests
test:
	go test ./...

# Format Go code
fmt:
	go fmt ./...

# Lint Go code
lint:
	golangci-lint run

# Update dependencies
update-deps:
	go get -u ./...
	cd front-end && npm update
