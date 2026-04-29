# Dockerization Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Provide a Dockerfile and docker-compose.yml for easy deployment of the imgstore application.

**Architecture:** 
- Multi-stage Docker build to keep the final image small.
- Static binary compilation using `CGO_ENABLED=0`.
- Docker Compose for orchestration with environment variable configuration and volume mounting.

**Tech Stack:** Docker, Docker Compose, Go, Alpine Linux

---

### Task 1: Create Dockerfile

**Files:**
- Create: `Dockerfile`

- [ ] **Step 1: Write Dockerfile content**

```dockerfile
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
```

- [ ] **Step 2: Verify Dockerfile existence**

Run: `ls -l Dockerfile`
Expected: File exists.

### Task 2: Create docker-compose.yml

**Files:**
- Create: `docker-compose.yml`

- [ ] **Step 1: Write docker-compose.yml content**

```yaml
version: '3.8'

services:
  img-store:
    build: .
    container_name: img-store
    ports:
      - "8882:8080"
    environment:
      - PORT=8080
      - DB_PATH=/app/data
      - IMAGE_TTL=672h
      - MAX_MEMORY_MB=1024
      - MAX_STORAGE_GB=20
      - AUTO_RESET_TTL=true
    volumes:
      - ./imgcache:/app/data
    restart: unless-stopped
```

- [ ] **Step 2: Verify docker-compose.yml existence**

Run: `ls -l docker-compose.yml`
Expected: File exists.

### Task 3: Commit changes

- [ ] **Step 1: Commit Docker configuration files**

Run: `git add Dockerfile docker-compose.yml && git commit -m "feat: add docker and docker-compose configuration"`
Expected: Commit successful.
