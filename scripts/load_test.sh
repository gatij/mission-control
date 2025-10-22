#!/bin/bash

# Mission Control Load Test Script
# Usage: ./scripts/load_test.sh <number_of_missions>

set -e  # Exit on any error

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Default values
COMMANDER_URL="http://localhost:8080"
API_VERSION="v1"

# Function to print colored output
print_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

print_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Function to show usage
show_usage() {
    echo "Usage: $0 <number_of_missions> [options]"
    echo ""
    echo "Options:"
    echo "  --url URL     Commander service URL (default: http://localhost:8080)"
    echo "  --batch SIZE  Batch size for progress updates (default: 10)"
    echo "  --delay MS    Delay between batches in milliseconds (default: 100)"
    echo "  --help        Show this help message"
    echo ""
    echo "Examples:"
    echo "  $0 100                    # Queue 100 missions"
    echo "  $0 50 --batch 5          # Queue 50 missions, progress every 5"
    echo "  $0 200 --delay 50        # Queue 200 missions with 50ms delay"
}

# Function to check if commander is healthy
check_commander_health() {
    print_info "Checking commander service health..."
    
    if curl -s "${COMMANDER_URL}/health" > /dev/null 2>&1; then
        print_success "Commander service is healthy"
        return 0
    else
        print_error "Commander service is not responding at ${COMMANDER_URL}"
        print_error "Please ensure the service is running: docker compose up -d"
        return 1
    fi
}

# Function to queue missions
queue_missions() {
    local num_missions=$1
    local batch_size=$2
    local delay_ms=$3
    
    print_info "Queuing ${num_missions} missions..."
    print_info "Batch size: ${batch_size}, Delay: ${delay_ms}ms"
    
    local failed_count=0
    local success_count=0
    
    for ((i=1; i<=num_missions; i++)); do
        # Generate mission data
        local mission_type="patrol"
        local priority=$((i % 10 + 1))
        local sector="Sector-$i"
        local duration="$((i % 4 + 1)) hours"
        local equipment_types=("standard" "advanced" "stealth" "heavy" "recon")
        local equipment=${equipment_types[$((i % 5))]}
        
        # Queue mission
        if curl -s -X POST "${COMMANDER_URL}/api/${API_VERSION}/missions" \
            -H "Content-Type: application/json" \
            -d "{
                \"type\": \"${mission_type}\",
                \"priority\": ${priority},
                \"parameters\": {
                    \"sector\": \"${sector}\",
                    \"duration\": \"${duration}\",
                    \"equipment\": \"${equipment}\",
                    \"mission_number\": \"$i\"
                }
            }" > /dev/null 2>&1; then
            ((success_count++))
        else
            ((failed_count++))
            print_warning "Failed to queue mission $i"
        fi
        
        # Progress update
        if [ $((i % batch_size)) -eq 0 ]; then
            local percentage=$((i * 100 / num_missions))
            print_info "Progress: $i/${num_missions} (${percentage}%) - Success: ${success_count}, Failed: ${failed_count}"
            
            # Small delay between batches
            if [ $delay_ms -gt 0 ]; then
                sleep "0.$(printf "%03d" $delay_ms)"
            fi
        fi
    done
    
    return $failed_count
}

# Function to get mission statistics
get_mission_stats() {
    print_info "Fetching mission statistics..."
    
    local response
    if response=$(curl -s "${COMMANDER_URL}/api/${API_VERSION}/missions" 2>/dev/null); then
        local total_count=$(echo "$response" | jq -r '.count // 0')
        local queued=$(echo "$response" | jq -r '.missions[] | select(.status=="QUEUED") | .mission_id' | wc -l)
        local in_progress=$(echo "$response" | jq -r '.missions[] | select(.status=="IN_PROGRESS") | .mission_id' | wc -l)
        local completed=$(echo "$response" | jq -r '.missions[] | select(.status=="COMPLETED") | .mission_id' | wc -l)
        local failed=$(echo "$response" | jq -r '.missions[] | select(.status=="FAILED") | .mission_id' | wc -l)
        
        echo ""
        print_success "=== MISSION STATISTICS ==="
        echo "Total Missions: $total_count"
        echo "Queued: $queued"
        echo "In Progress: $in_progress"
        echo "Completed: $completed"
        echo "Failed: $failed"
        
        if [ "$total_count" -gt 0 ]; then
            local completion_rate=$((completed * 100 / total_count))
            echo "Completion Rate: ${completion_rate}%"
        fi
    else
        print_error "Failed to fetch mission statistics"
        return 1
    fi
}

# Main execution
main() {
    echo "🚀 Mission Control Load Test Script"
    echo "=================================="
    
    # Parse command line arguments
    local num_missions=""
    local batch_size=10
    local delay_ms=100
    
    while [[ $# -gt 0 ]]; do
        case $1 in
            --url)
                COMMANDER_URL="$2"
                shift 2
                ;;
            --batch)
                batch_size="$2"
                shift 2
                ;;
            --delay)
                delay_ms="$2"
                shift 2
                ;;
            --help)
                show_usage
                exit 0
                ;;
            -*)
                print_error "Unknown option: $1"
                show_usage
                exit 1
                ;;
            *)
                if [ -z "$num_missions" ]; then
                    num_missions="$1"
                else
                    print_error "Too many arguments"
                    show_usage
                    exit 1
                fi
                shift
                ;;
        esac
    done
    
    # Validate input
    if [ -z "$num_missions" ]; then
        print_error "Number of missions is required"
        show_usage
        exit 1
    fi
    
    if ! [[ "$num_missions" =~ ^[0-9]+$ ]] || [ "$num_missions" -le 0 ]; then
        print_error "Number of missions must be a positive integer"
        exit 1
    fi
    
    if [ "$num_missions" -gt 1000 ]; then
        print_warning "Queuing ${num_missions} missions. This may take a while..."
        read -p "Continue? (y/N): " -n 1 -r
        echo
        if [[ ! $REPLY =~ ^[Yy]$ ]]; then
            print_info "Operation cancelled"
            exit 0
        fi
    fi
    
    # Check prerequisites
    if ! command -v curl &> /dev/null; then
        print_error "curl is required but not installed"
        exit 1
    fi
    
    if ! command -v jq &> /dev/null; then
        print_warning "jq not found. Statistics will be limited"
    fi
    
    # Execute load test
    local start_time=$(date +%s)
    
    check_commander_health || exit 1
    
    print_info "Starting load test with ${num_missions} missions..."
    
    if queue_missions "$num_missions" "$batch_size" "$delay_ms"; then
        local failed_count=$?
        local end_time=$(date +%s)
        local duration=$((end_time - start_time))
        
        echo ""
        print_success "=== LOAD TEST COMPLETED ==="
        echo "Total Time: ${duration} seconds"
        echo "Missions Queued: $((num_missions - failed_count))/${num_missions}"
        
        if [ $failed_count -eq 0 ]; then
            print_success "All missions queued successfully! 🎉"
        else
            print_warning "${failed_count} missions failed to queue"
        fi
        
        # Wait a moment for initial processing
        print_info "Waiting 3 seconds for initial processing..."
        sleep 3
        
        get_mission_stats
        
        echo ""
        print_info "You can monitor progress with:"
        echo "  curl ${COMMANDER_URL}/api/${API_VERSION}/missions | jq"
        echo "  docker logs mission-control-soldier-1 -f"
    else
        print_error "Load test failed"
        exit 1
    fi
}

# Run main function with all arguments
main "$@"
