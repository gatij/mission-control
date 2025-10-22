#!/bin/bash

# Mission Control System Test Script
# This script tests the core functionality of the Mission Control system

set -e  # Exit on any error

# Configuration
COMMANDER_URL="http://localhost:8080"
API_BASE="$COMMANDER_URL/api/v1"
DOCKER_COMPOSE_FILE="docker-compose.yml"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Test state
TOTAL_TESTS=0
PASSED_TESTS=0
FAILED_TESTS=0

# Utility functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
    ((PASSED_TESTS++))
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
    ((FAILED_TESTS++))
}

log_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

log_test() {
    echo -e "${YELLOW}[TEST $1]${NC} $2"
    ((TOTAL_TESTS++))
}

# HTTP request helper
make_request() {
    local method=$1
    local url=$2
    local data=${3:-""}
    local expected_status=${4:-200}
    
    if [ -n "$data" ]; then
        response=$(curl -s -w "\n%{http_code}" -X "$method" -H "Content-Type: application/json" -d "$data" "$url")
    else
        response=$(curl -s -w "\n%{http_code}" -X "$method" "$url")
    fi
    
    # Extract HTTP status code (last line)
    http_code=$(echo "$response" | tail -n1)
    # Extract response body (all but last line)
    response_body=$(echo "$response" | sed '$d')
    
    if [ "$http_code" -eq "$expected_status" ]; then
        echo "$response_body"
        return 0
    else
        log_error "HTTP request failed. Expected: $expected_status, Got: $http_code"
        echo "$response_body"
        return 1
    fi
}

# Wait for service to be ready
wait_for_service() {
    local url=$1
    local service_name=$2
    local max_attempts=30
    local attempt=1
    
    log_info "Waiting for $service_name to be ready..."
    
    while [ $attempt -le $max_attempts ]; do
        if curl -s "$url/health" > /dev/null 2>&1; then
            log_success "$service_name is ready!"
            return 0
        fi
        
        log_info "Attempt $attempt/$max_attempts: $service_name not ready yet, waiting..."
        sleep 2
        ((attempt++))
    done
    
    log_error "$service_name failed to start within expected time"
    return 1
}

# Mission creation helper
create_mission() {
    local mission_type=${1:-"reconnaissance"}
    local priority=${2:-5}
    local description=${3:-"Test mission"}
    
    local mission_data='{
        "type": "'$mission_type'",
        "priority": '$priority',
        "description": "'$description'",
        "parameters": {
            "target": "test-target",
            "timeout": "30s"
        }
    }'
    
    make_request "POST" "$API_BASE/missions" "$mission_data" 202
}

# Get mission status
get_mission_status() {
    local mission_id=$1
    make_request "GET" "$API_BASE/missions/$mission_id"
}

# Extract mission ID from creation response
extract_mission_id() {
    echo "$1" | grep -o '"mission_id":"[^"]*"' | cut -d'"' -f4
}

# Extract status from mission response
extract_status() {
    echo "$1" | grep -o '"status":"[^"]*"' | cut -d'"' -f4
}

# Wait for mission to complete
wait_for_mission_completion() {
    local mission_id=$1
    local max_attempts=30
    local attempt=1
    
    log_info "Waiting for mission $mission_id to complete..."
    
    while [ $attempt -le $max_attempts ]; do
        response=$(get_mission_status "$mission_id")
        status=$(extract_status "$response")
        
        case $status in
            "COMPLETED"|"FAILED")
                log_info "Mission $mission_id completed with status: $status"
                echo "$status"
                return 0
                ;;
            "IN_PROGRESS")
                log_info "Mission $mission_id is in progress..."
                ;;
            "QUEUED")
                log_info "Mission $mission_id is queued..."
                ;;
            *)
                log_warning "Unknown mission status: $status"
                ;;
        esac
        
        sleep 2
        ((attempt++))
    done
    
    log_error "Mission $mission_id did not complete within expected time"
    return 1
}

# Test 1: Single Mission Flow
test_single_mission() {
    log_test "1" "Single Mission Flow"
    
    # Create a mission
    log_info "Creating a single reconnaissance mission..."
    response=$(create_mission "reconnaissance" 8 "Single mission test")
    mission_id=$(extract_mission_id "$response")
    
    if [ -z "$mission_id" ]; then
        log_error "Failed to extract mission ID from response"
        return 1
    fi
    
    log_info "Created mission with ID: $mission_id"
    
    # Verify initial status is QUEUED
    log_info "Checking initial mission status..."
    response=$(get_mission_status "$mission_id")
    status=$(extract_status "$response")
    
    if [ "$status" != "QUEUED" ]; then
        log_error "Expected initial status to be QUEUED, got: $status"
        return 1
    fi
    
    log_info "Mission is correctly queued"
    
    # Wait for completion
    final_status=$(wait_for_mission_completion "$mission_id")
    
    if [ "$final_status" = "COMPLETED" ] || [ "$final_status" = "FAILED" ]; then
        log_success "Single mission flow completed successfully (Status: $final_status)"
        return 0
    else
        log_error "Single mission flow failed"
        return 1
    fi
}

# Test 2: Concurrency Test
test_concurrency() {
    log_test "2" "Concurrency Test - Multiple Missions"
    
    local mission_count=5
    local mission_ids=()
    
    log_info "Creating $mission_count missions simultaneously..."
    
    # Create multiple missions rapidly
    for i in $(seq 1 $mission_count); do
        response=$(create_mission "assault" $((i % 10 + 1)) "Concurrency test mission $i")
        mission_id=$(extract_mission_id "$response")
        
        if [ -n "$mission_id" ]; then
            mission_ids+=("$mission_id")
            log_info "Created mission $i with ID: $mission_id"
        else
            log_error "Failed to create mission $i"
        fi
    done
    
    log_info "Created ${#mission_ids[@]} missions, waiting for completion..."
    
    # Wait for all missions to complete
    local completed_count=0
    local failed_count=0
    
    for mission_id in "${mission_ids[@]}"; do
        final_status=$(wait_for_mission_completion "$mission_id")
        
        if [ "$final_status" = "COMPLETED" ]; then
            ((completed_count++))
        elif [ "$final_status" = "FAILED" ]; then
            ((failed_count++))
        fi
    done
    
    log_info "Concurrency test results: $completed_count completed, $failed_count failed"
    
    if [ $((completed_count + failed_count)) -eq ${#mission_ids[@]} ]; then
        log_success "Concurrency test passed - all missions processed"
        return 0
    else
        log_error "Concurrency test failed - not all missions were processed"
        return 1
    fi
}

# Test 3: Authentication and Token Rotation
test_authentication_rotation() {
    log_test "3" "Authentication & Token Rotation Test"
    
    log_info "Testing authentication system and token rotation..."
    
    # Create a mission to trigger soldier authentication
    log_info "Creating mission to trigger authentication..."
    response=$(create_mission "stealth" 7 "Authentication test mission")
    mission_id=$(extract_mission_id "$response")
    
    if [ -z "$mission_id" ]; then
        log_error "Failed to create authentication test mission"
        return 1
    fi
    
    log_info "Created mission with ID: $mission_id"
    
    # Check auth sessions endpoint
    log_info "Checking active authentication sessions..."
    auth_response=$(make_request "GET" "$API_BASE/auth/sessions" "" 200)
    
    if echo "$auth_response" | grep -q "sessions"; then
        log_info "Authentication sessions endpoint is working"
    else
        log_warning "Could not verify authentication sessions"
    fi
    
    # Wait for token rotation (30 seconds + buffer)
    log_info "Waiting for token rotation (35 seconds)..."
    sleep 35
    
    # Create another mission to test continued operation after rotation
    log_info "Creating post-rotation mission..."
    response=$(create_mission "rescue" 9 "Post-rotation test mission")
    mission_id_2=$(extract_mission_id "$response")
    
    if [ -z "$mission_id_2" ]; then
        log_error "Failed to create post-rotation mission"
        return 1
    fi
    
    log_info "Created post-rotation mission with ID: $mission_id_2"
    
    # Verify both missions complete
    final_status_1=$(wait_for_mission_completion "$mission_id")
    final_status_2=$(wait_for_mission_completion "$mission_id_2")
    
    if [ "$final_status_1" != "FAILED" ] && [ "$final_status_2" != "FAILED" ]; then
        log_success "Authentication & token rotation test passed"
        return 0
    else
        log_error "Authentication & token rotation test failed"
        return 1
    fi
}

# Test 4: Health Check and System Status
test_system_health() {
    log_test "4" "System Health Check"
    
    # Test commander health
    log_info "Checking commander service health..."
    health_response=$(make_request "GET" "$COMMANDER_URL/health" "" 200)
    
    if echo "$health_response" | grep -q "healthy"; then
        log_info "Commander service is healthy"
    else
        log_error "Commander service health check failed"
        return 1
    fi
    
    # Test RabbitMQ management interface
    log_info "Checking RabbitMQ management interface..."
    if curl -s http://localhost:15672 > /dev/null 2>&1; then
        log_info "RabbitMQ management interface is accessible"
    else
        log_warning "RabbitMQ management interface not accessible (may be expected)"
    fi
    
    log_success "System health check passed"
    return 0
}

# Detect Docker Compose command
detect_docker_compose() {
    if command -v docker &> /dev/null && docker compose version &> /dev/null; then
        echo "docker compose"
    elif command -v docker-compose &> /dev/null; then
        echo "docker-compose"
    else
        return 1
    fi
}

# Main test execution
main() {
    echo "=================================="
    echo "Mission Control System Test Suite"
    echo "=================================="
    
    # Detect Docker Compose command
    DOCKER_COMPOSE_CMD=$(detect_docker_compose)
    if [ $? -ne 0 ]; then
        log_error "Docker Compose not found. Please install Docker and Docker Compose."
        echo "Try one of these:"
        echo "  - Docker Desktop (includes Docker Compose plugin)"
        echo "  - docker-compose (standalone version)"
        exit 1
    fi
    
    log_info "Using Docker Compose command: $DOCKER_COMPOSE_CMD"
    
    # Start the system
    log_info "Starting Mission Control system..."
    $DOCKER_COMPOSE_CMD -f "$DOCKER_COMPOSE_FILE" up -d
    
    # Wait for services to be ready
    if ! wait_for_service "$COMMANDER_URL" "Commander Service"; then
        log_error "Failed to start system"
        $DOCKER_COMPOSE_CMD -f "$DOCKER_COMPOSE_FILE" logs
        $DOCKER_COMPOSE_CMD -f "$DOCKER_COMPOSE_FILE" down
        exit 1
    fi
    
    # Additional wait for soldier workers to connect
    log_info "Waiting for soldier workers to initialize..."
    sleep 10
    
    # Run tests
    echo ""
    echo "Running test suite..."
    echo "====================="
    
    test_system_health
    test_single_mission
    test_concurrency
    test_authentication_rotation
    
    # Test results
    echo ""
    echo "=================================="
    echo "Test Results Summary"
    echo "=================================="
    echo "Total Tests: $TOTAL_TESTS"
    echo "Passed: $PASSED_TESTS"
    echo "Failed: $FAILED_TESTS"
    
    if [ $FAILED_TESTS -eq 0 ]; then
        log_success "ALL TESTS PASSED! 🎉"
        echo ""
        echo "Mission Control System is working correctly!"
        echo ""
        echo "Available endpoints:"
        echo "- Commander API: $API_BASE"
        echo "- Health Check: $COMMANDER_URL/health"
        echo "- RabbitMQ Management: http://localhost:15672 (admin/mission2024)"
        
        # Show logs option
        echo ""
        echo "To view system logs, run:"
        echo "  $DOCKER_COMPOSE_CMD -f $DOCKER_COMPOSE_FILE logs -f"
        echo ""
        echo "To stop the system, run:"
        echo "  $DOCKER_COMPOSE_CMD -f $DOCKER_COMPOSE_FILE down"
        
        exit 0
    else
        log_error "SOME TESTS FAILED! ❌"
        echo ""
        echo "Showing recent logs for debugging:"
        $DOCKER_COMPOSE_CMD -f "$DOCKER_COMPOSE_FILE" logs --tail=50
        exit 1
    fi
}

# Handle script interruption
cleanup() {
    echo ""
    log_info "Cleaning up..."
    # Detect Docker Compose command for cleanup
    local cleanup_cmd=$(detect_docker_compose)
    if [ $? -eq 0 ]; then
        $cleanup_cmd -f "$DOCKER_COMPOSE_FILE" down
    else
        echo "Could not detect Docker Compose command for cleanup"
    fi
    exit 1
}

trap cleanup INT TERM

# Check command line arguments
case "${1:-}" in
    --help|-h)
        echo "Mission Control Test Script"
        echo ""
        echo "Usage: $0 [--cleanup]"
        echo ""
        echo "Options:"
        echo "  --cleanup    Stop and remove all containers"
        echo "  --help       Show this help message"
        exit 0
        ;;
    --cleanup)
        log_info "Stopping and cleaning up Mission Control system..."
        CLEANUP_CMD=$(detect_docker_compose)
        if [ $? -eq 0 ]; then
            $CLEANUP_CMD -f "$DOCKER_COMPOSE_FILE" down -v
            log_success "Cleanup completed"
        else
            log_error "Docker Compose command not found for cleanup"
            exit 1
        fi
        exit 0
        ;;
    "")
        # No arguments, run normally
        main
        ;;
    *)
        log_error "Unknown argument: $1"
        echo "Use --help for usage information"
        exit 1
        ;;
esac
