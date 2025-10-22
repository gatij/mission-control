# Multi-stage build for Mission Control Services
# Supports both commander and soldier services through build args

ARG SERVICE_TYPE=commander
ARG GO_VERSION=1.23

# Build stage
FROM golang:${GO_VERSION}-alpine AS builder

# Install build dependencies
RUN apk --no-cache add ca-certificates git

# Set working directory
WORKDIR /app

# Copy go module files for better layer caching
COPY go.mod go.sum ./

# Download dependencies (cached layer)
RUN go mod download && go mod verify

# Copy source code (selective copying via .dockerignore)
COPY cmd/ ./cmd/
COPY internal/ ./internal/

# Build argument for service type
ARG SERVICE_TYPE

# Build the specified service with optimizations
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags='-w -s -extldflags "-static"' \
    -a -installsuffix cgo \
    -o ${SERVICE_TYPE} ./cmd/${SERVICE_TYPE}

# Runtime stage - minimal Alpine image
FROM alpine:3.18

# Install runtime dependencies
RUN apk --no-cache add ca-certificates tzdata wget && \
    addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup

# Set working directory
WORKDIR /app

# Copy binary from builder stage
ARG SERVICE_TYPE
COPY --from=builder /app/${SERVICE_TYPE} ./${SERVICE_TYPE}

# Create healthcheck script first (as root)
RUN if [ "${SERVICE_TYPE}" = "commander" ]; then \
        printf '#!/bin/sh\nwget -q --tries=1 -O /dev/null http://[::1]:8080/health || wget -q --tries=1 -O /dev/null http://127.0.0.1:8080/health || exit 1\n' > /app/healthcheck.sh; \
    else \
        printf '#!/bin/sh\necho "Soldier worker is running"\n' > /app/healthcheck.sh; \
    fi

# Change ownership to non-root user for all files
RUN chown appuser:appgroup ${SERVICE_TYPE} /app/healthcheck.sh && \
    chmod +x ${SERVICE_TYPE} /app/healthcheck.sh

# Switch to non-root user for security
USER appuser

# Set default environment variables
ENV SERVICE_TYPE=${SERVICE_TYPE}
ENV LOG_LEVEL=info
ENV LOG_FORMAT=json

# Conditional health check
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD /app/healthcheck.sh

# Dynamic entry point
ENTRYPOINT sh -c "./${SERVICE_TYPE}"
