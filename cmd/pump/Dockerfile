# Build stage
FROM golang:1.25-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git sqlite

# Set working directory
WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o pump cmd/pump/main.go

# Final stage
FROM alpine:latest

# Install runtime dependencies
RUN apk --no-cache add ca-certificates

# Create app user
RUN addgroup -g 1001 -S appgroup && \
    adduser -u 1001 -S appuser -G appgroup

# Set working directory
WORKDIR /app

# Create necessary directories
RUN mkdir -p logs && \
    chown -R appuser:appgroup /app

# Copy binary from builder stage
COPY --from=builder /app/pump .

# Copy default configuration
COPY --from=builder /app/config.pump.json ./config.json

# Switch to non-root user
USER appuser

# Health check (check if process is running)
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD pgrep pump || exit 1

# Set environment variables
ENV COMPONENT_TYPE=pump
ENV LOG_OUTPUT_PATH=/app/logs/pump.log

# Run the application
CMD ["./pump", "-config", "config.json"]