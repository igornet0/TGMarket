# TGMarket Makefile
# Commands for managing the microservices architecture

.PHONY: help build run stop clean test lint docker-build docker-run docker-stop migrate

# Default target
help:
	@echo "TGMarket Microservices - Available Commands:"
	@echo ""
	@echo "Development:"
	@echo "  make run-auth        - Run auth service locally"
	@echo "  make run-user        - Run user service locally"
	@echo "  make run-product     - Run product service locally"
	@echo "  make run-cart        - Run cart service locally"
	@echo "  make run-all         - Run all services locally"
	@echo ""
	@echo "Docker:"
	@echo "  make docker-build    - Build all Docker images"
	@echo "  make docker-run      - Run all services with Docker Compose"
	@echo "  make docker-stop     - Stop all Docker containers"
	@echo "  make docker-clean    - Clean up Docker resources"
	@echo ""
	@echo "Database:"
	@echo "  make migrate         - Run database migrations"
	@echo "  make db-reset         - Reset database with sample data"
	@echo ""
	@echo "Utilities:"
	@echo "  make test            - Run all tests"
	@echo "  make lint            - Run linter"
	@echo "  make clean           - Clean build artifacts"

# Development commands
run-auth:
	@echo "Starting Auth Service..."
	cd services/auth && PORT=8001 go run main.go

run-user:
	@echo "Starting User Service..."
	cd services/user && PORT=8002 go run main.go

run-product:
	@echo "Starting Product Service..."
	cd services/product && PORT=8003 go run main.go

run-cart:
	@echo "Starting Cart Service..."
	cd services/cart && PORT=8004 go run main.go

run-order:
	@echo "Starting Order Service..."
	cd services/order && PORT=8005 go run main.go

run-payment:
	@echo "Starting Payment Service..."
	cd services/payment && PORT=8006 go run main.go

run-inventory:
	@echo "Starting Inventory Service..."
	cd services/inventory && PORT=8007 go run main.go

run-notification:
	@echo "Starting Notification Service..."
	cd services/notification && PORT=8009 go run main.go

run-gateway:
	@echo "Starting Gateway Service..."
	cd services/gateway && PORT=8080 go run main.go

run-delivery:
	@echo "Starting Delivery Service..."
	cd services/delivery && PORT=8008 go run main.go

run-search:
	@echo "Starting Search Service..."
	cd services/search && PORT=8010 go run main.go

run-analytics:
	@echo "Starting Analytics Service..."
	cd services/analytics && PORT=8011 go run main.go

run-admin:
	@echo "Starting Admin Service..."
	cd services/admin && PORT=8012 go run main.go

run-all:
	@echo "Starting all services..."
	@echo "Make sure PostgreSQL and Redis are running!"
	@echo "Auth Service: http://localhost:8001"
	@echo "User Service: http://localhost:8002"
	@echo "Product Service: http://localhost:8003"
	@echo "Cart Service: http://localhost:8004"
	@echo "Order Service: http://localhost:8005"
	@echo "Payment Service: http://localhost:8006"
	@echo "Inventory Service: http://localhost:8007"
	@echo "Delivery Service: http://localhost:8008"
	@echo "Notification Service: http://localhost:8009"
	@echo "Search Service: http://localhost:8010"
	@echo "Analytics Service: http://localhost:8011"
	@echo "Admin Service: http://localhost:8012"
	@echo "Gateway Service: http://localhost:8080"
	@echo ""
	@echo "Starting services in background..."
	@make run-auth &
	@make run-user &
	@make run-product &
	@make run-cart &
	@make run-order &
	@make run-payment &
	@make run-inventory &
	@make run-delivery &
	@make run-notification &
	@make run-search &
	@make run-analytics &
	@make run-admin &
	@make run-gateway &
	@echo "All services started!"

# Docker commands
docker-build:
	@echo "Building Docker images..."
	docker-compose -f deployments/docker/docker-compose.yml build

docker-run:
	@echo "Starting services with Docker Compose..."
	docker-compose -f deployments/docker/docker-compose.yml up -d
	@echo "Services started! Check status with: docker-compose -f deployments/docker/docker-compose.yml ps"

docker-stop:
	@echo "Stopping Docker containers..."
	docker-compose -f deployments/docker/docker-compose.yml down

docker-clean:
	@echo "Cleaning up Docker resources..."
	docker-compose -f deployments/docker/docker-compose.yml down -v --remove-orphans
	docker system prune -f

# Database commands
migrate:
	@echo "Running database migrations..."
	@echo "This will be implemented when we add migration tools"

db-reset:
	@echo "Resetting database with sample data..."
	@echo "Make sure PostgreSQL is running!"
	psql -h localhost -U postgres -d tgmarket -f scripts/init.sql

# Utility commands
test:
	@echo "Running tests..."
	go test ./...

lint:
	@echo "Running linter..."
	golangci-lint run

clean:
	@echo "Cleaning build artifacts..."
	find . -name "*.exe" -delete
	find . -name "*.exe~" -delete
	find . -name "*.o" -delete
	find . -name "*.a" -delete
	find . -name "*.so" -delete
	find . -name "*.dylib" -delete
	find . -name "*.test" -delete
	find . -name "*.out" -delete
	find . -name "main" -delete

# Install dependencies
install:
	@echo "Installing Go dependencies..."
	go mod download
	go mod tidy

# Setup development environment
setup:
	@echo "Setting up development environment..."
	@echo "1. Installing dependencies..."
	@make install
	@echo "2. Creating .env file..."
	@cp .env.example .env 2>/dev/null || echo "Please create .env file manually"
	@echo "3. Starting PostgreSQL and Redis..."
	@echo "Please make sure PostgreSQL and Redis are installed and running"
	@echo "4. Running database setup..."
	@make db-reset
	@echo "Setup complete! Run 'make run-all' to start all services"

# Health check
health:
	@echo "Checking service health..."
	@curl -s http://localhost:8001/health | jq . || echo "Auth service not responding"
	@curl -s http://localhost:8002/health | jq . || echo "User service not responding"
	@curl -s http://localhost:8003/health | jq . || echo "Product service not responding"
	@curl -s http://localhost:8004/health | jq . || echo "Cart service not responding"
	@curl -s http://localhost:8005/health | jq . || echo "Order service not responding"
	@curl -s http://localhost:8006/health | jq . || echo "Payment service not responding"
	@curl -s http://localhost:8007/health | jq . || echo "Inventory service not responding"
	@curl -s http://localhost:8008/health | jq . || echo "Delivery service not responding"
	@curl -s http://localhost:8009/health | jq . || echo "Notification service not responding"
	@curl -s http://localhost:8010/health | jq . || echo "Search service not responding"
	@curl -s http://localhost:8011/health | jq . || echo "Analytics service not responding"
	@curl -s http://localhost:8012/health | jq . || echo "Admin service not responding"
	@curl -s http://localhost:8080/health | jq . || echo "Gateway service not responding"
