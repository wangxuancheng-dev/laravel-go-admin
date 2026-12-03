# Build stage
FROM golang:1.27.1-bookworm AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/laravel-go-admin .

FROM node:22-bookworm AS frontend
WORKDIR /src
COPY package.json package-lock.json* ./
RUN npm ci
COPY . .
RUN npm run build

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=backend /out/laravel-go-admin /app/laravel-go-admin
COPY --from=frontend /src/public /app/public
COPY --from=backend /src/resources /app/resources
COPY --from=backend /src/.env.example /app/.env.example
ENV APP_ENV=production
EXPOSE 8000
CMD ["/app/laravel-go-admin", "serve", "--host", "0.0.0.0", "--port", "8000"]
