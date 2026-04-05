#!/bin/bash
# Deploy script for the application

set -euo pipefail

# Build the binary
echo "Building..."
go build -o /tmp/myapp ./cmd/myapp

# Run tests
echo "Running tests..."
go test ./...

# Deploy to staging
echo "Deploying to staging..."
scp /tmp/myapp staging:/opt/myapp/bin/

# Health check
echo "Checking health..."
curl -sf http://staging:8080/health || exit 1

# Deploy to production
echo "Deploying to production..."
scp /tmp/myapp prod:/opt/myapp/bin/

echo "Done."
