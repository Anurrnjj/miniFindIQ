# ---- Stage 1: build a static Linux binary ----
FROM golang:1.25-alpine AS builder
WORKDIR /app

# Copy everything, then let `go mod tidy` resolve and lock every dependency.
COPY . .
RUN go mod tidy

# Build a fully static binary (CGO off = no libc needed at runtime).
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o main .

# ---- Stage 2: minimal runtime image ----
FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget

# Non-root user.
RUN adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=builder /app/main .
USER appuser

EXPOSE 8002

HEALTHCHECK --interval=15s --timeout=3s --retries=5 \
  CMD wget -qO- http://localhost:8002/health || exit 1

CMD ["./main"]
