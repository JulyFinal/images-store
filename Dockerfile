# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Copy go.mod and go.sum and download dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build static binary
RUN CGO_ENABLED=0 GOOS=linux go build -o img-server main.go

# Run stage
FROM alpine:latest

# Install ca-certificates for potential HTTPS needs
RUN apk --no-cache add ca-certificates

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/img-server .

# Expose port
EXPOSE 8080

# Define volume for data persistence
VOLUME ["/app/data"]

# Run the server
ENTRYPOINT ["./img-server"]
