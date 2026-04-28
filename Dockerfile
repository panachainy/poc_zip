# syntax=docker/dockerfile:1
# ---------------------------------------------------------------------------
# Dockerfile — build & run the main program (pre-compiled binary)
#
# Build:  docker build -t poc-zip .
# Run:    docker run --rm poc-zip
# ---------------------------------------------------------------------------

# ── Stage 1: compile ────────────────────────────────────────────────────────
FROM golang:1.23-alpine AS builder

WORKDIR /app

# Cache dependency layer
COPY go.mod ./
RUN go mod download

# Build a static binary (CGO disabled for minimal Alpine compatibility)
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /poc-zip .

# ── Stage 2: minimal runtime ─────────────────────────────────────────────────
FROM alpine:3.20

RUN apk add --no-cache ca-certificates && \
    addgroup -S app && adduser -S app -G app

WORKDIR /app
COPY --from=builder /poc-zip /app/poc-zip

RUN chown -R app:app /app
USER app

ENTRYPOINT ["/app/poc-zip"]
