.PHONY: bench bench-encode bench-decode bench-level bench-bufsize test-mem bench-all

dev:
	go run main.go

# Run all benchmarks
bench-all:
	go test -bench=. -benchmem -count=3 ./...

# Encode throughput
bench-encode:
	go test -bench=BenchmarkEncode -benchmem -count=3 ./...

# Decode throughput
bench-decode:
	go test -bench=BenchmarkDecode -benchmem -count=3 ./...

# Compare gzip compression levels
bench-level:
	go test -bench=BenchmarkGzipLevel -benchmem ./...

# Compare bufio buffer sizes
bench-bufsize:
	go test -bench=BenchmarkBufferSize -benchmem ./...

# Memory profile (1M records, shows heap stats)
test-mem:
	go test -run=TestMemoryProfile -v ./...

# CPU profile — opens pprof interactively
pprof-cpu:
	go test -bench=BenchmarkEncode -cpuprofile=cpu.out ./...
	go tool pprof cpu.out

# Mem profile — opens pprof interactively
pprof-mem:
	go test -bench=BenchmarkEncode -memprofile=mem.out ./...
	go tool pprof mem.out

# Clean generated profile files
clean:
	rm -f cpu.out mem.out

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

# Run a specific benchmark, e.g.: make docker-bench-run TARGET=BenchmarkEncode
docker-bench-run: docker-build
	docker run --rm \
		--cpus="$(DOCKER_CPUS)" \
		--memory="$(DOCKER_MEMORY)" \
		$(DOCKER_IMAGE) \
		-test.bench=$(TARGET) -test.benchmem -test.count=3 -test.v

# Simulate a low-end server: 1 CPU, 256 MB
docker-bench-low: docker-build
	docker run --rm \
		--cpus="1" \
		--memory="256m" \
		$(DOCKER_IMAGE)

# Simulate a high-end server: 8 CPU, 4 GB
docker-bench-high: docker-build
	docker run \
		--cpus="8" \
		--memory="4g" \
		$(DOCKER_IMAGE)
