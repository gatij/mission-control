#!/bin/bash

# Mission Control Authentication Monitor Script
# Usage: ./scripts/monitor_auth.sh [options]

set -e  # Exit on any error

# Color definitions
RED='\033[0;31m'         # Errors/Failures
GREEN='\033[0;32m'       # Success
YELLOW='\033[1;33m'      # Warnings
BLUE='\033[0;34m'        # Info
PURPLE='\033[0;35m'      # Rotation events
CYAN='\033[0;36m'        # Validation events
BRIGHT_RED='\033[1;31m'  # Critical errors
BRIGHT_GREEN='\033[1;32m' # Important success
WHITE='\033[1;37m'       # Timestamps
GRAY='\033[0;37m'        # Secondary info
NC='\033[0m'             # No Color

# Emoji for better visibility
SUCCESS_EMOJI="✅"
FAILURE_EMOJI="❌"
WARNING_EMOJI="⚠️"
INFO_EMOJI="ℹ️"
ROTATION_EMOJI="🔄"
VALIDATION_EMOJI="🔑"
AUTH_EMOJI="🔐"
REFRESH_EMOJI="🔃"
REVOKE_EMOJI="🚫"

# Function to print colored output with timestamp
print_auth_event() {
    local color=$1
    local emoji=$2
    local event_type=$3
    local message=$4
    local timestamp=$(date '+%H:%M:%S')
    
    echo -e "${WHITE}[${timestamp}]${NC} ${emoji} ${color}[${event_type}]${NC} ${message}"
}

# Function to extract soldier ID from log line
extract_soldier_id() {
    echo "$1" | grep -o '"soldier_id":"[^"]*"' | cut -d'"' -f4 | head -1
}

# Function to extract error from log line
extract_error() {
    echo "$1" | grep -o '"error":"[^"]*"' | cut -d'"' -f4 | head -1
}

# Function to extract IP from log line
extract_ip() {
    echo "$1" | grep -o '"remote_ip":"[^"]*"' | cut -d'"' -f4 | head -1
}

# Function to show usage
show_usage() {
    echo -e "${AUTH_EMOJI} ${BRIGHT_GREEN}Mission Control Authentication Monitor${NC}"
    echo "================================================================"
    echo ""
    echo "Usage: $0 [options]"
    echo ""
    echo "Options:"
    echo "  --success-only    Show only successful auth events"
    echo "  --failures-only   Show only failed auth events"
    echo "  --rotation-only   Show only token rotation events"
    echo "  --no-color        Disable color output"
    echo "  --help           Show this help message"
    echo ""
    echo "Events monitored:"
    echo "  ${SUCCESS_EMOJI} Authentication Success"
    echo "  ${FAILURE_EMOJI} Authentication Failures"
    echo "  ${VALIDATION_EMOJI} Token Validation"
    echo "  ${ROTATION_EMOJI} Token Rotation"
    echo "  ${REFRESH_EMOJI} Token Refresh"
    echo "  ${REVOKE_EMOJI} Token Revocation"
    echo ""
}

# Function to process auth events
process_auth_event() {
    local line="$1"
    local filter="$2"
    
    local soldier_id=$(extract_soldier_id "$line")
    local error_msg=$(extract_error "$line")
    local remote_ip=$(extract_ip "$line")
    
    # Authentication Success
    if echo "$line" | grep -q "auth_success"; then
        if [[ "$filter" != "failures-only" && "$filter" != "rotation-only" ]]; then
            local msg="Authentication SUCCESS"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            [[ -n "$remote_ip" ]] && msg="$msg - IP: $remote_ip"
            print_auth_event "$BRIGHT_GREEN" "$SUCCESS_EMOJI" "AUTH-SUCCESS" "$msg"
        fi
    
    # Authentication Failed
    elif echo "$line" | grep -q "auth_failed"; then
        if [[ "$filter" != "success-only" && "$filter" != "rotation-only" ]]; then
            local msg="Authentication FAILED"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            [[ -n "$remote_ip" ]] && msg="$msg - IP: $remote_ip"
            print_auth_event "$BRIGHT_RED" "$FAILURE_EMOJI" "AUTH-FAILED" "$msg"
        fi
    
    # Token Validation Success
    elif echo "$line" | grep -q "token_validated"; then
        if [[ "$filter" != "failures-only" && "$filter" != "rotation-only" ]]; then
            local msg="Token validation SUCCESS"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            print_auth_event "$GREEN" "$VALIDATION_EMOJI" "VALIDATE-OK" "$msg"
        fi
    
    # Token Validation Failed
    elif echo "$line" | grep -q "token_invalid\|token_validation_error"; then
        if [[ "$filter" != "success-only" && "$filter" != "rotation-only" ]]; then
            local msg="Token validation FAILED"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            [[ -n "$error_msg" ]] && msg="$msg - Error: $error_msg"
            print_auth_event "$RED" "$FAILURE_EMOJI" "VALIDATE-FAIL" "$msg"
        fi
    
    # Token Rotation Success
    elif echo "$line" | grep -q "token_rotated"; then
        if [[ "$filter" != "success-only" && "$filter" != "failures-only" ]] || [[ "$filter" == "rotation-only" ]]; then
            local msg="Token rotation SUCCESS"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            local refresh_count=$(echo "$line" | grep -o '"refresh_count":[0-9]*' | cut -d':' -f2)
            [[ -n "$refresh_count" ]] && msg="$msg - Count: $refresh_count"
            print_auth_event "$PURPLE" "$ROTATION_EMOJI" "ROTATE-OK" "$msg"
        fi
    
    # Token Rotation Failed
    elif echo "$line" | grep -q "rotation_failed\|rotation_storage_failed"; then
        if [[ "$filter" != "success-only" ]] || [[ "$filter" == "rotation-only" ]]; then
            local msg="Token rotation FAILED"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            [[ -n "$error_msg" ]] && msg="$msg - Error: $error_msg"
            print_auth_event "$BRIGHT_RED" "$FAILURE_EMOJI" "ROTATE-FAIL" "$msg"
        fi
    
    # Token Refresh Success
    elif echo "$line" | grep -q "token_refreshed"; then
        if [[ "$filter" != "failures-only" && "$filter" != "rotation-only" ]]; then
            local msg="Token refresh SUCCESS"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            local refresh_count=$(echo "$line" | grep -o '"refresh_count":[0-9]*' | cut -d':' -f2)
            [[ -n "$refresh_count" ]] && msg="$msg - Count: $refresh_count"
            print_auth_event "$CYAN" "$REFRESH_EMOJI" "REFRESH-OK" "$msg"
        fi
    
    # Token Generation Failed
    elif echo "$line" | grep -q "token_generation_failed"; then
        if [[ "$filter" != "success-only" && "$filter" != "rotation-only" ]]; then
            local msg="Token generation FAILED"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            [[ -n "$error_msg" ]] && msg="$msg - Error: $error_msg"
            print_auth_event "$BRIGHT_RED" "$FAILURE_EMOJI" "GEN-FAILED" "$msg"
        fi
    
    # Token Storage Failed
    elif echo "$line" | grep -q "token_storage_failed"; then
        if [[ "$filter" != "success-only" && "$filter" != "rotation-only" ]]; then
            local msg="Token storage FAILED"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            [[ -n "$error_msg" ]] && msg="$msg - Error: $error_msg"
            print_auth_event "$RED" "$FAILURE_EMOJI" "STORE-FAILED" "$msg"
        fi
    
    # Token Revoked
    elif echo "$line" | grep -q "token_revoked"; then
        if [[ "$filter" != "failures-only" && "$filter" != "rotation-only" ]]; then
            local msg="Token REVOKED"
            [[ -n "$soldier_id" ]] && msg="$msg - Soldier: $soldier_id"
            print_auth_event "$YELLOW" "$REVOKE_EMOJI" "REVOKED" "$msg"
        fi
    
    # Token Rotation Loop Events
    elif echo "$line" | grep -q "Token rotation loop started"; then
        if [[ "$filter" != "success-only" && "$filter" != "failures-only" ]] || [[ "$filter" == "rotation-only" ]]; then
            print_auth_event "$BLUE" "$INFO_EMOJI" "ROTATION-START" "Token rotation loop started"
        fi
    
    elif echo "$line" | grep -q "Performing token rotation"; then
        if [[ "$filter" != "success-only" && "$filter" != "failures-only" ]] || [[ "$filter" == "rotation-only" ]]; then
            local session_count=$(echo "$line" | grep -o '"active_sessions":[0-9]*' | cut -d':' -f2)
            local msg="Performing token rotation"
            [[ -n "$session_count" ]] && msg="$msg - Active sessions: $session_count"
            print_auth_event "$PURPLE" "$ROTATION_EMOJI" "ROTATING" "$msg"
        fi
    
    elif echo "$line" | grep -q "Token rotation completed"; then
        if [[ "$filter" != "success-only" && "$filter" != "failures-only" ]] || [[ "$filter" == "rotation-only" ]]; then
            local rotated=$(echo "$line" | grep -o '"rotated_count":[0-9]*' | cut -d':' -f2)
            local errors=$(echo "$line" | grep -o '"error_count":[0-9]*' | cut -d':' -f2)
            local total=$(echo "$line" | grep -o '"total_sessions":[0-9]*' | cut -d':' -f2)
            local msg="Token rotation completed"
            [[ -n "$rotated" ]] && msg="$msg - Rotated: $rotated"
            [[ -n "$errors" ]] && msg="$msg - Errors: $errors"
            [[ -n "$total" ]] && msg="$msg - Total: $total"
            
            if [[ "$errors" != "0" && -n "$errors" ]]; then
                print_auth_event "$YELLOW" "$WARNING_EMOJI" "ROTATE-DONE" "$msg"
            else
                print_auth_event "$PURPLE" "$ROTATION_EMOJI" "ROTATE-DONE" "$msg"
            fi
        fi
    fi
}

# Main execution
main() {
    # Parse command line arguments
    local filter=""
    local no_color=false
    
    while [[ $# -gt 0 ]]; do
        case $1 in
            --success-only)
                filter="success-only"
                shift
                ;;
            --failures-only)
                filter="failures-only"
                shift
                ;;
            --rotation-only)
                filter="rotation-only"
                shift
                ;;
            --no-color)
                no_color=true
                # Disable all colors if requested
                RED='' GREEN='' YELLOW='' BLUE='' PURPLE='' CYAN=''
                BRIGHT_RED='' BRIGHT_GREEN='' WHITE='' GRAY='' NC=''
                shift
                ;;
            --help)
                show_usage
                exit 0
                ;;
            *)
                echo -e "${RED}Unknown option: $1${NC}"
                show_usage
                exit 1
                ;;
        esac
    done
    
    # Display header
    echo -e "${AUTH_EMOJI} ${BRIGHT_GREEN}Mission Control Authentication Monitor${NC}"
    echo -e "${GRAY}=============================================${NC}"
    
    case "$filter" in
        "success-only")
            echo -e "${GREEN}Filter: SUCCESS events only${NC}"
            ;;
        "failures-only")
            echo -e "${RED}Filter: FAILURE events only${NC}"
            ;;
        "rotation-only")
            echo -e "${PURPLE}Filter: ROTATION events only${NC}"
            ;;
        *)
            echo -e "${BLUE}Filter: ALL authentication events${NC}"
            ;;
    esac
    
    echo -e "${GRAY}Started at $(date)${NC}"
    echo ""
    
    # Check if Docker Compose is running
    if ! docker compose ps &>/dev/null; then
        echo -e "${RED}${FAILURE_EMOJI} Docker Compose is not running!${NC}"
        echo -e "${YELLOW}Please start with: docker compose up -d${NC}"
        exit 1
    fi
    
    # Start monitoring
    echo -e "${INFO_EMOJI} ${BLUE}Monitoring authentication events... (Press Ctrl+C to stop)${NC}"
    echo ""
    
    # Follow logs and process auth events
    docker compose logs -f 2>/dev/null | while IFS= read -r line; do
        # Only process lines that contain auth-related keywords
        if echo "$line" | grep -E -q "(auth_success|auth_failed|token_validated|token_invalid|token_validation_error|token_rotated|rotation_failed|rotation_storage_failed|token_refreshed|token_generation_failed|token_storage_failed|token_revoked|Token rotation)"; then
            process_auth_event "$line" "$filter"
        fi
    done
}

# Handle Ctrl+C gracefully
trap 'echo -e "\n${INFO_EMOJI} ${BLUE}Monitoring stopped.${NC}"; exit 0' INT

# Run main function with all arguments
main "$@"
