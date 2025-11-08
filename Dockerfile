# Multi-stage build for optimal size and caching

# Stage 1: Playwright browser installer
FROM node:18-bookworm-slim AS pw-builder

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    curl \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
RUN npm install -g playwright@1.52.0 && \
    npx playwright install chromium && \
    npx playwright install-deps chromium && \
    npm cache clean --force && \
    rm -rf /root/.npm

# Stage 2: Go builder
FROM golang:1.23-bookworm AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -a -installsuffix cgo \
    -o api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o installpw ./cmd/installpw && \
    strip api installpw 2>/dev/null || true

# Stage 3: Final runtime image
FROM debian:bookworm-slim

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    tzdata \
    libnss3 \
    libx11-6 \
    libx11-xcb1 \
    libxcomposite1 \
    libxdamage1 \
    libxext6 \
    libxfixes3 \
    libxrandr2 \
    libxkbcommon0 \
    libgbm1 \
    libglib2.0-0 \
    libcairo2 \
    libpango-1.0-0 \
    libdrm2 \
    libxshmfence1 \
    libatk1.0-0 \
    libatk-bridge2.0-0 \
    libatspi2.0-0 \
    libgtk-3-0 \
    fonts-liberation \
    fonts-noto-color-emoji \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get clean

ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
ENV HOME=/home/appuser

RUN groupadd -g 1000 appuser && \
    useradd -u 1000 -g appuser -s /bin/bash -m -d /home/appuser appuser && \
    mkdir -p /app /ms-playwright && \
    chown -R appuser:appuser /app /home/appuser /ms-playwright

COPY --from=pw-builder --chown=appuser:appuser /ms-playwright /ms-playwright

WORKDIR /app

COPY --from=builder --chown=appuser:appuser /app/api /app/api
COPY --from=builder --chown=appuser:appuser /app/installpw /app/installpw

USER appuser

RUN /app/installpw

HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD pgrep -f api || exit 1

CMD ["./api"]
