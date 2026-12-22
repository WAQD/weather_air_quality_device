# syntax=docker/dockerfile:1
# Dockerfile for the Go website backend.
# docker build --tag waqd_website_go:latest . -f src/waqd_website/Dockerfile.go
#
# Multi-stage build: frontend and Go compiler/toolchain stay in build stages;
# the final image contains only the static binary, the built frontend, and
# the runtime locales.
#
# Stage 1: Build the Vue.js frontend
FROM node:24-alpine AS frontend-builder
WORKDIR /app
COPY src/waqd_assets ./src/waqd_assets
COPY src/waqd_website/ui/package*.json ./src/waqd_website/ui/
RUN cd src/waqd_website/ui && npm ci
COPY src/waqd_website/ui/ ./src/waqd_website/ui/
# VCS_REF stamps the frontend version string (vite.config.ts); without it the
# build falls back to "unknown" because the Docker context has no .git.
ARG VCS_REF
RUN cd src/waqd_website/ui && npm run build

# Stage 2: Build the Go server
# CGO is required for the sqlite3 driver; the alpine base needs gcc/musl-dev.
FROM golang:1.27-alpine AS go-builder
RUN apk add --no-cache gcc musl-dev
WORKDIR /build
# Cache module downloads separately from source changes.
COPY src/waqd_website/go/go.mod src/waqd_website/go/go.sum ./
RUN go mod download
COPY src/waqd_website/go/ ./
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /build/waqd-website .

# Stage 3: Production image
# Hardened: non-root user, no package manager surface beyond the base,
# CA certificates for outbound HTTPS (Open-Meteo, Nominatim, SMTP STARTTLS).
# Runtime hardening (no-new-privileges, read-only rootfs, dropped caps)
# belongs in the k8s securityContext.
FROM alpine:latest
RUN apk add --no-cache ca-certificates && \
    adduser -D -H waqd
USER waqd
WORKDIR /home/waqd

# Static binary
COPY --from=go-builder --chown=waqd:waqd /build/waqd-website ./waqd-website

# Built frontend (served by the Go server as SPA + static assets)
COPY --from=frontend-builder --chown=waqd:waqd /app/src/waqd_website/ui/dist ./ui/dist

# Runtime locales for widget weather string localization.
COPY --chown=waqd:waqd src/waqd_assets/locales ./src/waqd_assets/locales

EXPOSE 8080
ENTRYPOINT ["/home/waqd/waqd-website", "-port", "8080"]