# ---- Stage 1: build the Next.js app ----
FROM node:20-alpine AS builder
WORKDIR /app
# Copy manifests first for better layer caching.
COPY package.json package-lock.json* ./
RUN npm install
COPY . .
# Produces .next/standalone (a self-contained Node server).
RUN npm run build

# ---- Stage 2: minimal runtime ----
FROM node:20-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production
ENV PORT=3000

# Non-root user.
RUN addgroup -g 10001 app && adduser -D -u 10001 -G app app

# Copy only what the standalone server needs.
COPY --from=builder /app/.next/standalone ./
COPY --from=builder /app/.next/static ./.next/static

USER app
EXPOSE 3000

HEALTHCHECK --interval=15s --timeout=3s --retries=5 \
  CMD wget -qO- http://localhost:3000/ || exit 1

CMD ["node", "server.js"]
