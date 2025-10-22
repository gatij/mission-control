#!/bin/bash

# Mission Control Statistics Script
# Usage: ./scripts/get_mission_stats.sh [options]

set -e  # Exit on any error

# Color definitions
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
PURPLE='\033[0;35m'
CYAN='\033[0;36m'
BRIGHT_GREEN='\033[1;32m'
WHITE='\033[1;37m'
GRAY='\033[0;37m'
NC='\033[0m' # No Color

# Emoji definitions
STATS_EMOJI="🎯"
CHART_EMOJI="📊"
LIST_EMOJI="📋"
TREND_EMOJI="📈"
QUEUED_EMOJI="⏳"
PROGRESS_EMOJI="🔄"
SUCCESS_EMOJI="✅"
FAILED_EMOJI="❌"

# Default configuration
COMMANDER_URL="http://localhost:8080"
OUTPUT_FORMAT="normal"
USE_COLOR=true

# Function to show usage
show_usage() {
    echo -e "${STATS_EMOJI} ${BRIGHT_GREEN}Mission Control Statistics${NC}"
    echo "=========================================="
    echo ""
    echo "Usage: $0 [options]"
    echo ""
    echo "Options:"
    echo "  --json          Output raw JSON data"
    echo "  --compact       Single line summary output"
    echo "  --no-color      Disable color output"
    echo "  --url=URL       Commander service URL (default: http://localhost:8080)"
    echo "  --help          Show this help message"
    echo ""
    echo "Examples:"
    echo "  $0                    # Normal colored output"
    echo "  $0 --compact         # Compact summary"
    echo "  $0 --json           # Raw JSON for scripting"
    echo "  $0 --no-color       # Plain text output"
    echo ""
}

# Function to make API call and get missions
get_missions() {
    local url="$1"
    
    # Check if commander service is reachable
    if ! curl -s --connect-timeout 5 "${url}/health" >/dev/null 2>&1; then
        echo -e "${RED}❌ Error: Cannot reach Commander service at ${url}${NC}" >&2
        echo -e "${YELLOW}💡 Make sure the system is running: docker compose up -d${NC}" >&2
        exit 1
    fi
    
    # Fetch all missions
    local response
    if ! response=$(curl -s --connect-timeout 10 "${url}/api/v1/missions" 2>/dev/null); then
        echo -e "${RED}❌ Error: Failed to fetch missions from ${url}/api/v1/missions${NC}" >&2
        exit 1
    fi
    
    # Check if response is valid JSON
    if ! echo "$response" | jq . >/dev/null 2>&1; then
        echo -e "${RED}❌ Error: Invalid JSON response from API${NC}" >&2
        echo -e "${GRAY}Response: $response${NC}" >&2
        exit 1
    fi
    
    echo "$response"
}

# Function to process mission data and generate statistics
process_missions() {
    local json_data="$1"
    
    # Extract missions array
    local missions
    if ! missions=$(echo "$json_data" | jq -r '.missions // []' 2>/dev/null); then
        echo -e "${RED}❌ Error: Cannot parse missions data${NC}" >&2
        exit 1
    fi
    
    # Count missions by status
    local total_count queued_count progress_count completed_count failed_count
    total_count=$(echo "$missions" | jq 'length' 2>/dev/null || echo "0")
    queued_count=$(echo "$missions" | jq '[.[] | select(.status == "QUEUED")] | length' 2>/dev/null || echo "0")
    progress_count=$(echo "$missions" | jq '[.[] | select(.status == "IN_PROGRESS")] | length' 2>/dev/null || echo "0")
    completed_count=$(echo "$missions" | jq '[.[] | select(.status == "COMPLETED")] | length' 2>/dev/null || echo "0")
    failed_count=$(echo "$missions" | jq '[.[] | select(.status == "FAILED")] | length' 2>/dev/null || echo "0")
    
    # Calculate success rate
    local finished_count success_rate
    finished_count=$((completed_count + failed_count))
    if [ "$finished_count" -gt 0 ]; then
        success_rate=$(echo "scale=1; $completed_count * 100 / $finished_count" | bc 2>/dev/null || echo "0.0")
    else
        success_rate="0.0"
    fi
    
    # Return statistics as JSON
    cat <<EOF
{
    "total": $total_count,
    "queued": $queued_count,
    "in_progress": $progress_count,
    "completed": $completed_count,
    "failed": $failed_count,
    "finished": $finished_count,
    "success_rate": $success_rate,
    "timestamp": "$(date '+%Y-%m-%d %H:%M:%S')"
}
EOF
}

# Function to display normal formatted output
display_normal() {
    local stats="$1"
    
    local total queued progress completed failed success_rate timestamp
    total=$(echo "$stats" | jq -r '.total')
    queued=$(echo "$stats" | jq -r '.queued')
    progress=$(echo "$stats" | jq -r '.in_progress')
    completed=$(echo "$stats" | jq -r '.completed')
    failed=$(echo "$stats" | jq -r '.failed')
    success_rate=$(echo "$stats" | jq -r '.success_rate')
    timestamp=$(echo "$stats" | jq -r '.timestamp')
    
    if [ "$USE_COLOR" = true ]; then
        echo -e ""
        echo -e "${STATS_EMOJI} ${BRIGHT_GREEN}Mission Control Statistics${NC} ${GRAY}(${timestamp})${NC}"
        echo -e "${GRAY}════════════════════════════════════════════════${NC}"
        echo -e "${CHART_EMOJI} ${WHITE}Total Missions: ${CYAN}${total}${NC}"
        echo -e ""
        echo -e "${LIST_EMOJI} ${WHITE}Status Breakdown:${NC}"
        echo -e "   ${QUEUED_EMOJI} ${YELLOW}QUEUED:      ${queued}${NC}"
        echo -e "   ${PROGRESS_EMOJI} ${BLUE}IN_PROGRESS:  ${progress}${NC}"
        echo -e "   ${SUCCESS_EMOJI} ${GREEN}COMPLETED:    ${completed}${NC}"
        echo -e "   ${FAILED_EMOJI} ${RED}FAILED:       ${failed}${NC}"
        echo -e ""
        echo -e "${TREND_EMOJI} ${WHITE}Success Rate: ${GREEN}${success_rate}%${NC} ${GRAY}(${completed} completed out of $((completed + failed)) finished)${NC}"
        echo -e ""
    else
        echo ""
        echo "Mission Control Statistics (${timestamp})"
        echo "============================================"
        echo "Total Missions: ${total}"
        echo ""
        echo "Status Breakdown:"
        echo "   QUEUED:      ${queued}"
        echo "   IN_PROGRESS: ${progress}"
        echo "   COMPLETED:   ${completed}"
        echo "   FAILED:      ${failed}"
        echo ""
        echo "Success Rate: ${success_rate}% (${completed} completed out of $((completed + failed)) finished)"
        echo ""
    fi
}

# Function to display compact output
display_compact() {
    local stats="$1"
    
    local total queued progress completed failed success_rate
    total=$(echo "$stats" | jq -r '.total')
    queued=$(echo "$stats" | jq -r '.queued')
    progress=$(echo "$stats" | jq -r '.in_progress')
    completed=$(echo "$stats" | jq -r '.completed')
    failed=$(echo "$stats" | jq -r '.failed')
    success_rate=$(echo "$stats" | jq -r '.success_rate')
    
    if [ "$USE_COLOR" = true ]; then
        echo -e "${STATS_EMOJI} Total: ${CYAN}${total}${NC} | ${QUEUED_EMOJI} Queued: ${YELLOW}${queued}${NC} | ${PROGRESS_EMOJI} Progress: ${BLUE}${progress}${NC} | ${SUCCESS_EMOJI} Completed: ${GREEN}${completed}${NC} | ${FAILED_EMOJI} Failed: ${RED}${failed}${NC} | ${TREND_EMOJI} Success: ${GREEN}${success_rate}%${NC}"
    else
        echo "Total: ${total} | Queued: ${queued} | Progress: ${progress} | Completed: ${completed} | Failed: ${failed} | Success: ${success_rate}%"
    fi
}

# Function to display JSON output
display_json() {
    local stats="$1"
    echo "$stats" | jq .
}

# Main execution
main() {
    # Parse command line arguments
    while [[ $# -gt 0 ]]; do
        case $1 in
            --json)
                OUTPUT_FORMAT="json"
                shift
                ;;
            --compact)
                OUTPUT_FORMAT="compact"
                shift
                ;;
            --no-color)
                USE_COLOR=false
                # Disable all colors if requested
                RED='' GREEN='' YELLOW='' BLUE='' PURPLE='' CYAN=''
                BRIGHT_GREEN='' WHITE='' GRAY='' NC=''
                shift
                ;;
            --url=*)
                COMMANDER_URL="${1#*=}"
                shift
                ;;
            --help)
                show_usage
                exit 0
                ;;
            *)
                echo -e "${RED}Unknown option: $1${NC}" >&2
                show_usage
                exit 1
                ;;
        esac
    done
    
    # Check dependencies
    if ! command -v curl >/dev/null 2>&1; then
        echo -e "${RED}❌ Error: curl is required but not installed${NC}" >&2
        exit 1
    fi
    
    if ! command -v jq >/dev/null 2>&1; then
        echo -e "${RED}❌ Error: jq is required but not installed${NC}" >&2
        echo -e "${YELLOW}💡 Install with: brew install jq${NC}" >&2
        exit 1
    fi
    
    if ! command -v bc >/dev/null 2>&1; then
        echo -e "${RED}❌ Error: bc is required but not installed${NC}" >&2
        echo -e "${YELLOW}💡 Install with: brew install bc${NC}" >&2
        exit 1
    fi
    
    # Fetch and process data
    local missions_data statistics
    missions_data=$(get_missions "$COMMANDER_URL")
    statistics=$(process_missions "$missions_data")
    
    # Display results based on format
    case "$OUTPUT_FORMAT" in
        "json")
            display_json "$statistics"
            ;;
        "compact")
            display_compact "$statistics"
            ;;
        *)
            display_normal "$statistics"
            ;;
    esac
}

# Run main function with all arguments
main "$@"
