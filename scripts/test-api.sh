#!/bin/bash

# TGMarket API Test Script
# This script tests the basic functionality of all microservices

echo "🧪 Testing TGMarket Microservices API"
echo "====================================="

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Function to test endpoint
test_endpoint() {
    local service_name=$1
    local endpoint=$2
    local expected_status=$3
    
    echo -n "Testing $service_name: $endpoint ... "
    
    response=$(curl -s -o /dev/null -w "%{http_code}" "$endpoint")
    
    if [ "$response" = "$expected_status" ]; then
        echo -e "${GREEN}✓ OK${NC}"
    else
        echo -e "${RED}✗ FAILED (Status: $response)${NC}"
    fi
}

# Function to test with data
test_post_endpoint() {
    local service_name=$1
    local endpoint=$2
    local data=$3
    local expected_status=$4
    
    echo -n "Testing $service_name POST: $endpoint ... "
    
    response=$(curl -s -o /dev/null -w "%{http_code}" -X POST \
        -H "Content-Type: application/json" \
        -d "$data" \
        "$endpoint")
    
    if [ "$response" = "$expected_status" ]; then
        echo -e "${GREEN}✓ OK${NC}"
    else
        echo -e "${RED}✗ FAILED (Status: $response)${NC}"
    fi
}

echo ""
echo "🔍 Health Checks"
echo "==============="

# Test health endpoints
test_endpoint "Auth Service" "http://localhost:8001/health" "200"
test_endpoint "User Service" "http://localhost:8002/health" "200"
test_endpoint "Product Service" "http://localhost:8003/health" "200"
test_endpoint "Cart Service" "http://localhost:8004/health" "200"
test_endpoint "Order Service" "http://localhost:8005/health" "200"
test_endpoint "Payment Service" "http://localhost:8006/health" "200"
test_endpoint "Inventory Service" "http://localhost:8007/health" "200"
test_endpoint "Delivery Service" "http://localhost:8008/health" "200"
test_endpoint "Notification Service" "http://localhost:8009/health" "200"
test_endpoint "Search Service" "http://localhost:8010/health" "200"
test_endpoint "Analytics Service" "http://localhost:8011/health" "200"
test_endpoint "Admin Service" "http://localhost:8012/health" "200"
test_endpoint "Gateway Service" "http://localhost:8080/health" "200"

echo ""
echo "🔐 Auth Service Tests"
echo "===================="

# Test auth endpoints
test_post_endpoint "Auth Service" "http://localhost:8001/api/v1/auth/register" \
    '{"email":"test@example.com","username":"testuser","password":"password123","first_name":"Test","last_name":"User"}' \
    "201"

test_post_endpoint "Auth Service" "http://localhost:8001/api/v1/auth/login" \
    '{"email":"test@example.com","password":"password123"}' \
    "200"

echo ""
echo "👤 User Service Tests"
echo "==================="

# Test user endpoints (these will fail without auth token, but we can test the structure)
test_endpoint "User Service" "http://localhost:8002/api/v1/users/me" "401"

echo ""
echo "🛍️ Product Service Tests"
echo "========================"

# Test product endpoints
test_endpoint "Product Service" "http://localhost:8003/api/v1/categories" "200"
test_endpoint "Product Service" "http://localhost:8003/api/v1/products" "200"
test_endpoint "Product Service" "http://localhost:8003/api/v1/products/search?q=test" "200"

echo ""
echo "🛒 Cart Service Tests"
echo "===================="

# Test cart endpoints (these will fail without auth token, but we can test the structure)
test_endpoint "Cart Service" "http://localhost:8004/api/v1/cart/" "401"

echo ""
echo "📦 Order Service Tests"
echo "====================="

# Test order endpoints (these will fail without auth token, but we can test the structure)
test_endpoint "Order Service" "http://localhost:8005/api/v1/orders/" "401"

echo ""
echo "💳 Payment Service Tests"
echo "======================="

# Test payment endpoints
test_endpoint "Payment Service" "http://localhost:8006/api/v1/payments/methods" "401"

echo ""
echo "📊 Inventory Service Tests"
echo "========================="

# Test inventory endpoints (public)
test_endpoint "Inventory Service" "http://localhost:8007/api/v1/inventory/check?product_id=1&quantity=1" "200"

echo ""
echo "🔔 Notification Service Tests"
echo "============================"

# Test notification endpoints (these will fail without auth token, but we can test the structure)
test_endpoint "Notification Service" "http://localhost:8009/api/v1/notifications/" "401"

echo ""
echo "🌐 Gateway Service Tests"
echo "======================="

# Test gateway endpoints
test_endpoint "Gateway Service" "http://localhost:8080/api/v1/products/" "200"
test_endpoint "Gateway Service" "http://localhost:8080/api/v1/categories/" "200"

echo ""
echo "🚚 Delivery Service Tests"
echo "========================"

# Test delivery endpoints
test_endpoint "Delivery Service" "http://localhost:8008/api/v1/delivery/methods" "200"
test_endpoint "Delivery Service" "http://localhost:8008/api/v1/delivery/calculate" "400"

echo ""
echo "🔍 Search Service Tests"
echo "======================"

# Test search endpoints
test_endpoint "Search Service" "http://localhost:8010/api/v1/search?q=test" "200"
test_endpoint "Search Service" "http://localhost:8010/api/v1/search/suggestions?q=test" "200"
test_endpoint "Search Service" "http://localhost:8010/api/v1/search/trending" "200"

echo ""
echo "📊 Analytics Service Tests"
echo "========================="

# Test analytics endpoints
test_post_endpoint "Analytics Service" "http://localhost:8011/api/v1/analytics/track" \
    '{"event_type":"page_view","event_name":"home_page","session_id":"test-session-123","properties":{"page":"home"}}' \
    "200"

echo ""
echo "👨‍💼 Admin Service Tests"
echo "======================"

# Test admin endpoints (these will fail without auth token, but we can test the structure)
test_endpoint "Admin Service" "http://localhost:8012/api/v1/admin/dashboard" "401"
test_endpoint "Admin Service" "http://localhost:8012/api/v1/admin/users" "401"
test_endpoint "Admin Service" "http://localhost:8012/api/v1/admin/products" "401"

echo ""
echo "📊 Summary"
echo "=========="

echo -e "${YELLOW}Note: Some tests may fail if services are not running or if authentication is required.${NC}"
echo -e "${YELLOW}This is normal for protected endpoints without valid JWT tokens.${NC}"

echo ""
echo "🚀 To run the services:"
echo "  make docker-run    # Run with Docker"
echo "  make run-all       # Run locally"
echo ""
echo "📖 For more information, see README.md"
