dev:
	go run main.go

# ── Docker benchmark (resource-limited) ─────────────────────────────────────
DOCKER_IMAGE   ?= poc-zip-bench
DOCKER_CPUS    ?= 0.25
DOCKER_MEMORY  ?= 512m

# Build & run the main program in Docker (pre-compiled, resource-limited)
docker-run:
	docker build -t poc-zip .
	docker run --rm \
		--cpus="$(DOCKER_CPUS)" \
		--memory="$(DOCKER_MEMORY)" \
		poc-zip

# Build the benchmark image
docker-build:
	docker build -f Dockerfile.bench -t $(DOCKER_IMAGE) .

# Run all benchmarks inside the container with resource limits
docker-bench: docker-build
	docker run --rm \
		--cpus="$(DOCKER_CPUS)" \
		--memory="$(DOCKER_MEMORY)" \
		$(DOCKER_IMAGE)
