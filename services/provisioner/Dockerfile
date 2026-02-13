# STAGE 1: Build the Go binary
FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /src

# Cache module downloads
COPY services/provisioner/go.mod services/provisioner/go.sum ./
RUN go mod download

# Copy source and build
COPY services/provisioner/ ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w" \
    -o /provisioner \
    .

# STAGE 2: Prepare drizzle migration assets
FROM node:20-alpine AS migrator

WORKDIR /migrations

RUN printf '{"private":true}\n' > package.json && \
    npm install --ignore-scripts \
    drizzle-kit@^0.23.0 \
    drizzle-orm@^0.32.1 \
    postgres@^3.4.4

# Copy schema and config
COPY db/drizzle.config.ts db/schema.ts ./

# Generate migration SQL files from the schema
RUN npx drizzle-kit generate

# STAGE 3: Production image
FROM alpine:3.21

RUN apk add --no-cache \
    ca-certificates \
    tini \
    nodejs \
    npm

RUN addgroup -S provisioner && adduser -S provisioner -G provisioner

COPY --from=builder /provisioner /usr/local/bin/provisioner

COPY helm/medusa-store /charts/medusa-store

COPY --from=migrator /migrations /migrations

# Karma error definitions file
COPY services/provisioner/errors.json /app/errors.json

WORKDIR /app

ENV PORT=9000
ENV HELM_CHART_PATH=/charts/medusa-store
ENV ERRORS_DEFINATION_FILE=/app/errors.json

EXPOSE 9000

USER provisioner

ENTRYPOINT ["tini", "--"]

CMD ["provisioner", "api"]
