# Build stage
FROM golang:1.25-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git gcc musl-dev sqlite-dev

# Set working directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
ENV CGO_CFLAGS="-D_LARGEFILE64_SOURCE"
RUN CGO_ENABLED=1 GOOS=linux go build -a -installsuffix cgo -tags "sqlite_omit_load_extension" -o distribution cmd/distribution/main.go

# Final stage
FROM alpine:latest

# Install runtime dependencies
RUN apk --no-cache add ca-certificates sqlite

# Create app user
RUN addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup

# Set working directory
WORKDIR /app

# Create necessary directories
RUN mkdir -p data logs && \
    chown -R appuser:appgroup /app

# Copy binary from builder stage
COPY --from=builder /app/distribution .

# Copy default configuration
COPY --from=builder /app/config.distribution.json ./config.json

# Switch to non-root user
USER appuser

# Expose port
EXPOSE 9101

# Health check (TCP port check)
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD nc -z localhost 9101 || exit 1

# Set environment variables
ENV COMPONENT_TYPE=distribution
ENV DC_TCP_HOST=0.0.0.0
ENV LOG_OUTPUT_PATH=/app/logs/distribution.log

# Run the application
CMD ["./distribution", "-config", "config.json"]