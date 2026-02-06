.PHONY: all build test clean run-directory run-node run-client run-dashboard run-attacker \
	run-webapi run-web build-web run-llm-service \
	docker-build docker-up docker-down docker-logs docker-status \
	docker-client docker-attacker docker-ollama-pull docker-clean

# Build all binaries
all: build

build:
	go build -o bin/directory ./cmd/directory
	go build -o bin/node ./cmd/node
	go build -o bin/client ./cmd/client
	go build -o bin/dashboard ./cmd/dashboard
	go build -o bin/attacker ./cmd/attacker
	go build -o bin/webapi ./cmd/webapi
	go build -o bin/llm-service ./cmd/llm-service

# Run tests
test:
	go test -v ./...

# Clean build artifacts
clean:
	rm -rf bin/
	go clean

# ============================================
# Local Development (without Docker)
# ============================================

# Run directory server locally
run-directory:
	go run ./cmd/directory -addr :8080

# Run a node locally (usage: make run-node ID=entry-1 TYPE=entry PORT=9001)
run-node:
	go run ./cmd/node -id $(ID) -type $(TYPE) -addr :$(PORT) -directory http://localhost:8080

# Run client (usage: make run-client PROMPT="Hello")
run-client:
	go run ./cmd/client -directory http://localhost:8080 -v "$(PROMPT)"

# Run dashboard (demo mode)
run-dashboard:
	go run ./cmd/dashboard -demo

# Run dashboard with real SSE data (requires Docker network running)
run-dashboard-live:
	go run ./cmd/dashboard -directory http://localhost:8080 -demo=false

# Run attack simulator (requires network to be running)
run-attacker:
	go run ./cmd/attacker -directory http://localhost:8080 -duration 15s

# Run Web API server (for web dashboard query functionality)
run-webapi:
	go run ./cmd/webapi -directory http://localhost:8080

# Run LLM Service (external service that exit nodes connect to)
run-llm-service:
	go run ./cmd/llm-service -addr :8082 -ollama http://localhost:11434

# Run Web dashboard (Vue.js development server)
run-web:
	cd web && npm run dev

# Build Web dashboard
build-web:
	cd web && npm run build

# ============================================
# Docker Development
# ============================================

# Build all Docker images
docker-build:
	docker compose -f deployments/docker-compose.dev.yml build

# Start the ALIN network (directory + nodes + ollama)
docker-up:
	docker compose -f deployments/docker-compose.dev.yml up -d
	@echo ""
	@echo "ALIN Network starting..."
	@echo "Wait a few seconds for services to initialize."
	@echo ""
	@echo "Next steps:"
	@echo "  1. Pull Ollama model:  make docker-ollama-pull"
	@echo "  2. Check status:       make docker-status"
	@echo "  3. Send a query:       make docker-client PROMPT='Hello'"
	@echo "  4. Run attacker:       make docker-attacker"

# Stop and clean up
docker-down:
	docker compose -f deployments/docker-compose.dev.yml down -v --remove-orphans

# View logs
docker-logs:
	docker compose -f deployments/docker-compose.dev.yml logs -f

# View specific service logs (usage: make docker-logs-service SERVICE=exit-1)
docker-logs-service:
	docker compose -f deployments/docker-compose.dev.yml logs -f $(SERVICE)

# Check network status
docker-status:
	@echo "=== ALIN Network Status ==="
	@echo ""
	@echo "Containers:"
	@docker compose -f deployments/docker-compose.dev.yml ps
	@echo ""
	@echo "Directory Stats:"
	@curl -s http://localhost:8080/stats 2>/dev/null | jq . || echo "Directory not ready"
	@echo ""
	@echo "Registered Nodes:"
	@curl -s http://localhost:8080/nodes 2>/dev/null | jq '.[].id' || echo "No nodes registered"

# Pull Ollama model (run after docker-up)
docker-ollama-pull:
	@echo "Pulling llama3.2 model (this may take a while)..."
	docker compose -f deployments/docker-compose.dev.yml exec ollama ollama pull llama3.2

# Run client inside Docker (usage: make docker-client PROMPT="What is 2+2?")
docker-client:
	docker compose -f deployments/docker-compose.dev.yml run --rm client \
		-directory http://directory:8080 -v "$(PROMPT)"

# Run attacker TUI inside Docker
docker-attacker:
	docker compose -f deployments/docker-compose.dev.yml run --rm attacker \
		-directory http://directory:8080

# Full cleanup (remove images too)
docker-clean:
	docker compose -f deployments/docker-compose.dev.yml down -v --remove-orphans --rmi local

# ============================================
# Quick Demo (Local)
# ============================================

# Run a quick local demo (no Docker, no Ollama)
demo: build
	@echo "Starting ALIN demo..."
	@echo ""
	@echo "Step 1: Starting directory server..."
	@bin/directory -addr :8080 &
	@sleep 1
	@echo ""
	@echo "Step 2: Starting nodes..."
	@bin/node -id entry-1 -type entry -addr :9001 -directory http://localhost:8080 &
	@bin/node -id relay-1 -type relay -addr :9011 -directory http://localhost:8080 &
	@bin/node -id exit-1 -type exit -addr :9021 -directory http://localhost:8080 &
	@sleep 2
	@echo ""
	@echo "Step 3: Directory status:"
	@curl -s http://localhost:8080/stats | jq .
	@echo ""
	@echo "Nodes:"
	@curl -s http://localhost:8080/nodes | jq .
	@echo ""
	@echo "Demo ready! Run: make run-client PROMPT='Hello'"

# Stop demo processes
demo-stop:
	@pkill -f "bin/directory" || true
	@pkill -f "bin/node" || true
	@echo "Demo stopped"

# Development helpers
dev-setup:
	go mod download
	go mod tidy

# ============================================
# Help
# ============================================
help:
	@echo "ALIN - Anonymous LLM Inference Network"
	@echo ""
	@echo "Docker Commands (Recommended):"
	@echo "  make docker-build       Build all Docker images"
	@echo "  make docker-up          Start the network"
	@echo "  make docker-ollama-pull Pull the LLM model"
	@echo "  make docker-status      Check network status"
	@echo "  make docker-client PROMPT='...'  Send a query"
	@echo "  make docker-attacker    Run attack simulator"
	@echo "  make docker-logs        View all logs"
	@echo "  make docker-down        Stop the network"
	@echo ""
	@echo "Local Commands (Development):"
	@echo "  make demo               Start local demo"
	@echo "  make demo-stop          Stop local demo"
	@echo "  make run-client PROMPT='...'  Send a query"
	@echo "  make run-attacker       Run attack simulator"
	@echo ""
	@echo "Web Dashboard:"
	@echo "  make run-webapi         Start Web API server (port 8081)"
	@echo "  make run-web            Start Vue.js dev server (port 5173)"
	@echo "  make build-web          Build Vue.js for production"
	@echo ""
	@echo "LLM Service (External):"
	@echo "  make run-llm-service    Start LLM Service (port 8082)"
