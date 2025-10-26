#!/bin/bash

# Docker build script for fuel management system

set -e

echo "Building Docker images for Fuel Management System"
echo "================================================"

# Set image tag from environment or default
TAG=${TAG:-latest}
REGISTRY=${REGISTRY:-fuel-management}

echo "Using tag: $TAG"
echo "Using registry: $REGISTRY"

# Build headquarters image
echo ""
echo "Building headquarters image..."
docker build -f cmd/headquarters/Dockerfile -t ${REGISTRY}/headquarters:${TAG} .
if [ $? -eq 0 ]; then
    echo "✓ Headquarters image built successfully"
else
    echo "✗ Failed to build headquarters image"
    exit 1
fi

# Build distribution center image
echo ""
echo "Building distribution center image..."
docker build -f cmd/distribution/Dockerfile -t ${REGISTRY}/distribution:${TAG} .
if [ $? -eq 0 ]; then
    echo "✓ Distribution center image built successfully"
else
    echo "✗ Failed to build distribution center image"
    exit 1
fi

# Build pump image
echo ""
echo "Building pump image..."
docker build -f cmd/pump/Dockerfile -t ${REGISTRY}/pump:${TAG} .
if [ $? -eq 0 ]; then
    echo "✓ Pump image built successfully"
else
    echo "✗ Failed to build pump image"
    exit 1
fi

echo ""
echo "All Docker images built successfully!"
echo ""
echo "Available images:"
docker images | grep ${REGISTRY}

echo ""
echo "To run the system locally:"
echo "  docker-compose up -d"
echo ""
echo "To run in production mode:"
echo "  docker-compose -f docker-compose.production.yml up -d"
echo ""
echo "To push images to registry:"
echo "  docker push ${REGISTRY}/headquarters:${TAG}"
echo "  docker push ${REGISTRY}/distribution:${TAG}"
echo "  docker push ${REGISTRY}/pump:${TAG}"