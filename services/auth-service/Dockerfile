# ---- Stage 1: build a static Linux binary ----
# Multi-stage keeps the final image tiny (no Go toolchain shipped).
FROM golang:1.25-alpine AS builder
WORKDIR /app

# Copy everything, then let `go mod tidy` resolve and lock every dependency
# (it writes a complete go.sum). Simple and reliable for a learning project.
COPY . .
RUN go mod tidy

# Build a fully static binary (CGO off = no libc needed at runtime).
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o main .

# ---- Stage 2: minimal runtime image ----
FROM alpine:3.20
# wget is used by the HEALTHCHECK below.
RUN apk add --no-cache ca-certificates wget

# Run as a non-root user (security best practice, matches the real repo).
RUN adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=builder /app/main .
USER appuser

EXPOSE 8001

# Docker (and our deploy script) use this to know the container is alive.
HEALTHCHECK --interval=15s --timeout=3s --retries=5 \
  CMD wget -qO- http://localhost:8001/health || exit 1

CMD ["./main"]
