# Build stage
FROM golang:1.27.5-bookworm AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/laravel-go-admin .

FROM node:22-bookworm-slim AS frontend
WORKDIR /src
COPY package.json package-lock.json* ./
RUN npm ci
COPY . .
# Only the ssr stage uses this: other containers must reach it.
ENV SSR_HOST=0.0.0.0
RUN npm run build:ssr

# Server-side rendering (docker build --target ssr). Never publish its port.
FROM node:22-bookworm-slim AS ssr
WORKDIR /app
COPY --from=frontend /src/bootstrap/ssr /app/bootstrap/ssr
ENV NODE_ENV=production
USER node
EXPOSE 13714
CMD ["node", "bootstrap/ssr/app.js"]

FROM debian:bookworm-slim
# Tenant backups run pg_dump and psql, which must match the server's major version
# (postgres:16 in docker-compose.yml); Debian's own package is 15.
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl fonts-wqy-microhei \
    && curl -fsSL -o /usr/share/keyrings/pgdg.asc https://www.postgresql.org/media/keys/ACCC4CF8.asc \
    && echo "deb [signed-by=/usr/share/keyrings/pgdg.asc] https://apt.postgresql.org/pub/repos/apt bookworm-pgdg main" > /etc/apt/sources.list.d/pgdg.list \
    && apt-get update && apt-get install -y --no-install-recommends postgresql-client-16 \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=backend /out/laravel-go-admin /app/laravel-go-admin
COPY --from=frontend /src/public /app/public
COPY --from=backend /src/.env.example /app/.env.example
ENV APP_ENV=production
ENV SERVER_HOST=0.0.0.0
ENV SERVER_PORT=8000
ENV SERVER_BODY_TIMEOUT=120
# Image watermarks need a CJK font; the built-in Go font only covers Latin.
ENV WATERMARK_FONT=/usr/share/fonts/truetype/wqy/wqy-microhei.ttc
EXPOSE 8000
# Views are embedded; only public/ + storage/ + .env are required at runtime.
# Set TRUSTED_PROXIES when a reverse proxy terminates TLS in front of this container.
CMD ["/app/laravel-go-admin"]
