# Mission Control System

A secure, fault-tolerant command and control system for military operations, implementing asynchronous communication patterns with authentication and identity rotation.

## Table of Contents

- [Project Overview](#project-overview)
- [Architecture & Design](#architecture--design)
- [Technology Stack](#technology-stack)
- [Getting Started](#getting-started)
- [API Documentation](#api-documentation)
- [System Features](#system-features)
- [Testing](#testing)
- [Development](#development)
- [AI Usage Policy](#ai-usage-policy)

## Project Overview

### Scope and Objectives

The Mission Control System implements a secure, one-way command system where:

- **Commander's Camp**: Issues orders and tracks mission status through a REST API
- **Soldier Workers**: Execute missions asynchronously and report status back
- **Central Hub**: Manages secure communication via message queues (RabbitMQ)
- **Security Layer**: Implements JWT-based authentication with automatic token rotation

**Key Objectives:**
- ✅ Ensure soldiers never expose public endpoints (security through obscurity)
- ✅ Provide fault-tolerant, asynchronous communication
- ✅ Support concurrent mission execution across multiple workers
- ✅ Implement secure authentication with periodic identity rotation
- ✅ Maintain comprehensive audit trails and logging

### System Benefits

1. **Security**: One-way communication prevents exposure of field units
2. **Scalability**: Horizontal scaling of soldier workers based on workload
3. **Reliability**: Message queue ensures delivery and persistence
4. **Observability**: Comprehensive logging and health monitoring
5. **Flexibility**: Support for various mission types and priorities

## Architecture & Design

### System Architecture

```
┌─────────────────┐     ┌─────────────────┐     ┌─────────────────┐
│   Commander     │────▶│   RabbitMQ      │◀────│   Soldier       │
│   Camp          │     │   Message       │     │   Workers       │
│   (REST API)    │     │   Queue         │     │   (Background)  │
└─────────────────┘     └─────────────────┘     └─────────────────┘
         │                        │                        │
         ▼                        ▼                        ▼
   ┌─────────────┐     ┌─────────────┐         ┌─────────────┐
   │   Orders    │     │   Status    │         │   Auth      │
   │   Queue     │     │   Queue     │         │   Service   │
   └─────────────┘     └─────────────┘         └─────────────┘
```

### Design Patterns Applied

#### 1. Domain-Driven Design (DDD)
- **Domain Layer**: Core business logic (Mission, Authentication)
- **Application Layer**: Use cases and orchestration
- **Infrastructure Layer**: External dependencies (queues, storage, HTTP)
- **Interface Layer**: API handlers and main applications

#### 2. Command Query Responsibility Segregation (CQRS)
- **Commands**: Mission creation, status updates
- **Queries**: Mission status retrieval, system health

#### 3. Publisher-Subscriber Pattern
- **Publishers**: Commander (orders), Soldiers (status)
- **Subscribers**: Soldiers (orders), Commander (status)
- **Message Queue**: RabbitMQ provides reliable delivery

#### 4. Worker Pool Pattern
- **Concurrent Execution**: Multiple goroutines handle missions simultaneously  
- **Resource Management**: Bounded concurrency prevents resource exhaustion
- **Load Distribution**: Fair work distribution across available workers

#### 5. Circuit Breaker & Retry Pattern
- **Resilience**: Automatic retry with exponential backoff
- **Fail-Fast**: Circuit breaker prevents cascade failures
- **Health Monitoring**: Continuous health checks and recovery

### Technology Choices & Rationale

#### Message Queue: RabbitMQ
**Why RabbitMQ over alternatives:**
- ✅ **Reliability**: Message persistence and acknowledgments
- ✅ **Flexibility**: Multiple exchange types and routing patterns
- ✅ **Management**: Built-in monitoring and management interface
- ✅ **Maturity**: Battle-tested in production environments
- ✅ **Go Support**: Excellent Go client library (amqp091-go)

**Alternatives considered:**
- Apache Kafka: Overkill for this use case, more complex setup
- Redis Pub/Sub: Less reliable, no message persistence
- AWS SQS: Cloud vendor lock-in, additional complexity

#### Concurrency Model: Go Goroutines + Channels
**Why this approach:**
- ✅ **Lightweight**: Goroutines have minimal memory overhead
- ✅ **CSP Model**: Channels provide safe communication between goroutines
- ✅ **Built-in**: No external dependencies for concurrency
- ✅ **Scalable**: Can handle thousands of concurrent operations

**Implementation highlights:**
- Worker pool pattern limits resource usage
- Context-based cancellation for graceful shutdown
- Channel-based work distribution prevents race conditions

#### Authentication: JWT with Rotation
**Why JWT:**
- ✅ **Stateless**: No server-side session storage required
- ✅ **Self-contained**: All claims embedded in token
- ✅ **Standard**: Industry-standard with broad library support

**Rotation Strategy:**
- Short-lived tokens (30 seconds) minimize exposure window
- Automatic renewal before expiration
- Graceful handling of token transitions

#### Storage: In-Memory with Interface
**Why in-memory:**
- ✅ **Simplicity**: No external database dependencies
- ✅ **Performance**: Fastest possible access times
- ✅ **Demonstration**: Perfect for proof-of-concept

**Future extensibility:**
- Interface-based design allows easy database integration
- Prepared for Redis, PostgreSQL, or other storage backends

## Technology Stack

### Core Technologies
- **Language**: Go 1.21+ (chosen for concurrency primitives and performance)
- **Message Queue**: RabbitMQ 3.12 (reliable message delivery)
- **HTTP Framework**: Gorilla Mux (routing and middleware)
- **Logging**: Uber Zap (structured, high-performance logging)
- **Authentication**: JWT (golang-jwt library)

### Infrastructure
- **Containerization**: Docker (multi-stage builds for optimization)
- **Orchestration**: Docker Compose (local development and testing)
- **Health Checks**: Built-in health endpoints and Docker health checks
- **Monitoring**: Structured logging with correlation IDs

### Development Tools
- **Dependency Management**: Go Modules
- **Testing**: Go standard testing package + shell-based integration tests
- **Documentation**: Markdown with architectural diagrams

## Getting Started

### Prerequisites

- Docker 20.10+ and Docker Compose 2.0+
- Go 1.23+ (for development) 
- curl and jq (for testing)
- Make (optional, for build automation)

### Quick Start

1. **Clone and navigate to the project:**
   ```bash
   git clone <repository-url>
   cd mission-control
   ```

2. **Run the complete system:**
   ```bash
   chmod +x scripts/test_missions.sh
   ./scripts/test_missions.sh
   ```

This will:
- Build optimized Docker images using multi-stage builds
- Start all services (Commander, 3 Soldier Workers, RabbitMQ)
- Run comprehensive tests including load testing
- Display results and provide access information

### Manual Setup

1. **Start services with optimized builds:**
   ```bash
   docker-compose up -d --build
   ```

2. **Verify all services are healthy:**
   ```bash
   # Check service health
   curl http://localhost:8080/health
   
   # Verify RabbitMQ is running
   curl -u admin:mission2024 http://localhost:15672/api/overview
   
   # Check container status
   docker-compose ps
   ```

3. **View real-time logs with filtering:**
   ```bash
   # All services
   docker-compose logs -f
   
   # Specific service
   docker-compose logs -f commander
   docker-compose logs -f soldier-1
   
   # Filter authentication logs
   docker-compose logs -f | grep -i "auth\|token"
   ```

4. **Clean shutdown:**
   ```bash
   docker-compose down -v  # Remove volumes to clean state
   ```

### Architecture Diagram

```
┌─────────────────────────────────────────────────────────────────┐
│                    Mission Control System                      │
└─────────────────────────────────────────────────────────────────┘

External World                      System Boundary                     Internal Network
     │                                     │                                   │
     │ HTTP                               │                                   │
     ▼                                     ▼                                   ▼

┌─────────────┐                    ┌─────────────┐                   ┌─────────────────┐
│   Client    │──── POST/GET ────▶│  Commander  │                   │   RabbitMQ      │
│  (curl/UI)  │   /api/v1/missions │   Service   │                   │   Message Hub   │
└─────────────┘                    │  (Port 8080)│                   │  (Port 5672)    │
                                   └─────────────┘                   └─────────────────┘
                                         │                                     │
                                         │ AMQP                               │ AMQP
                                         ▼                                     ▼
                               ┌─────────────────┐                 ┌─────────────────┐
                               │   Orders Queue  │                 │  Status Queue   │
                               │    (Durable)    │                 │   (Durable)     │
                               └─────────────────┘                 └─────────────────┘
                                         │                                     │
                                         │ Pull                               │ Push
                                         ▼                                     ▲
                               ┌─────────────────┐                           │
                               │ Soldier Workers │───────────────────────────┘
                               │   (3 instances) │    Status Updates
                               │                 │
                               │ • soldier-1     │
                               │ • soldier-2     │
                               │ • soldier-3     │
                               └─────────────────┘

Authentication Flow:
┌─────────────┐    JWT Request    ┌─────────────┐    Token Store    ┌─────────────┐
│  Soldier    │─────────────────▶│    Auth     │─────────────────▶│   Memory    │
│  Worker     │◀────────────────│   Service   │◀────────────────│   Storage   │
└─────────────┘    JWT Response   └─────────────┘    Token Fetch   └─────────────┘
```

### Request-Response Flow

#### Mission Creation Flow
```
Client                Commander Service           RabbitMQ              Soldier Worker
  │                          │                      │                       │
  │─── POST /missions ──────▶│                      │                       │
  │                          │                      │                       │
  │                          │─── Validate ────────│                       │
  │                          │                      │                       │
  │                          │─── Generate ID ─────│                       │
  │                          │                      │                       │
  │                          │─── Publish Order ──▶│                       │
  │                          │                      │                       │
  │◀── 202 Accepted ────────│                      │                       │
  │    { mission_id: "..." }  │                      │                       │
  │                          │                      │                       │
  │                          │                      │─── Pull Order ──────▶│
  │                          │                      │                       │
  │                          │                      │◀── IN_PROGRESS ─────│
  │                          │◀── Status Update ───│                       │
  │                          │                      │                       │
  │─── GET /missions/id ────▶│                      │                       │
  │◀── Mission Status ──────│                      │                       │
  │                          │                      │                       │
  │                          │                      │◀── COMPLETED ──────│
  │                          │◀── Final Status ────│                       │
```

#### Authentication & Token Rotation Flow
```
Soldier Worker           Commander Service         Auth Service           Token Storage
      │                        │                       │                       │
      │─── Boot/Startup ──────▶│                       │                       │
      │                        │                       │                       │
      │                        │─── Auth Request ────▶│                       │
      │                        │                       │                       │
      │                        │                       │─── Generate JWT ────▶│
      │◀── JWT Token ─────────│◀── JWT Response ─────│                       │
      │                        │                       │                       │
      │─── Mission Updates ───▶│─── Validate Token ──▶│─── Check Token ─────▶│
      │    (with JWT)          │                       │                       │
      │                        │                       │◀── Token Valid ─────│
      │◀── Success ───────────│◀── Auth Success ─────│                       │
      │                        │                       │                       │
      │                        │    ⏰ 30s timer       │                       │
      │                        │                       │                       │
      │                        │─── Token Rotation ──▶│─── New JWT ─────────▶│
      │◀── New JWT ───────────│◀── Rotated Token ────│                       │
```

## API Documentation

### Base URL
```
http://localhost:8080/api/v1
```

### Authentication
The API uses JWT tokens for internal service authentication. External clients interact with the Commander API without authentication for this demonstration.

### Endpoints

#### Create Mission
**POST** `/missions`

Creates a new mission and queues it for execution.

**Request Body:**
```json
{
  "type": "reconnaissance|assault|stealth|rescue",
  "priority": 1-10,
  "description": "Mission description",
  "parameters": {
    "target": "target-identifier",
    "timeout": "30s"
  },
  "deadline": "2024-12-31T23:59:59Z" // optional
}
```

**Response (202 Accepted):**
```json
{
  "mission_id": "mission_12345",
  "status": "QUEUED",
  "message": "Mission queued successfully",
  "created_at": "2024-10-19T02:30:00Z"
}
```

**Example:**
```bash
curl -X POST http://localhost:8080/api/v1/missions \
  -H "Content-Type: application/json" \
  -d '{
    "type": "reconnaissance",
    "priority": 8,
    "description": "Perimeter sweep",
    "parameters": {
      "target": "sector-7",
      "timeout": "45s"
    }
  }'
```

#### Get Mission Status
**GET** `/missions/{mission_id}`

Retrieves the current status of a mission.

**Response (200 OK):**
```json
{
  "mission_id": "mission_12345",
  "type": "reconnaissance",
  "status": "IN_PROGRESS|QUEUED|COMPLETED|FAILED",
  "priority": 8,
  "description": "Perimeter sweep",
  "soldier_id": "soldier-1697234567",
  "created_at": "2024-10-19T02:30:00Z",
  "updated_at": "2024-10-19T02:30:15Z",
  "metadata": {
    "execution_duration": "15.5s",
    "worker_id": "soldier-1697234567"
  }
}
```

**Example:**
```bash
curl http://localhost:8080/api/v1/missions/mission_12345
```

#### List All Missions
**GET** `/missions`

Retrieves all missions with their current status.

**Query Parameters:**
- `status`: Filter by status (QUEUED, IN_PROGRESS, COMPLETED, FAILED)
- `limit`: Maximum number of results (default: 100)
- `offset`: Pagination offset (default: 0)

**Response (200 OK):**
```json
{
  "missions": [
    {
      "mission_id": "mission_12345",
      "status": "COMPLETED",
      "type": "reconnaissance",
      "priority": 8,
      "created_at": "2024-10-19T02:30:00Z"
    }
  ],
  "total": 1,
  "limit": 100,
  "offset": 0
}
```

#### System Health
**GET** `/health`

Returns system health status.

**Response (200 OK):**
```json
{
  "status": "healthy",
  "timestamp": "2024-10-19T02:30:00Z",
  "version": "1.0.0",
  "services": {
    "rabbitmq": "connected",
    "storage": "operational"
  }
}
```

#### Authentication Sessions
**GET** `/auth/sessions`

Returns active authentication sessions (for monitoring).

**Response (200 OK):**
```json
{
  "sessions": [
    {
      "soldier_id": "soldier-1697234567",
      "issued_at": "2024-10-19T02:30:00Z",
      "expires_at": "2024-10-19T02:30:30Z",
      "status": "active"
    }
  ],
  "total_active": 3
}
```

### Status Codes

- **200 OK**: Request successful
- **202 Accepted**: Mission queued successfully
- **400 Bad Request**: Invalid request format
- **404 Not Found**: Mission not found
- **500 Internal Server Error**: System error

### Error Response Format
```json
{
  "error": {
    "code": "INVALID_REQUEST",
    "message": "Mission type is required",
    "timestamp": "2024-10-19T02:30:00Z"
  }
}
```

## System Features

### Mission Types
- **Reconnaissance**: Information gathering (low risk, fast execution)
- **Assault**: Direct action missions (high risk, variable duration)
- **Stealth**: Covert operations (moderate risk, longer duration)
- **Rescue**: Extraction missions (high complexity, time-sensitive)

### Execution Characteristics
- **Priorities**: 1-10 (higher numbers = higher priority)
- **Concurrent Execution**: Multiple missions execute simultaneously
- **Realistic Simulation**: Variable execution times based on mission type
- **Success Rates**: Probabilistic outcomes based on mission complexity

### Security Features
- **Token Rotation**: Automatic JWT token renewal every 30 seconds
- **One-way Communication**: Soldiers never expose public endpoints
- **Audit Logging**: Complete trace of all operations
- **Health Monitoring**: Continuous system health checks

### Operational Features
- **Graceful Shutdown**: Clean service termination with ongoing mission completion
- **Error Recovery**: Automatic retry with exponential backoff
- **Resource Management**: Bounded concurrency prevents system overload
- **Load Balancing**: Work distribution across multiple soldier workers

## Testing

### Automated Test Suite

The system includes a comprehensive test script that validates:

1. **Single Mission Flow**: End-to-end mission lifecycle
2. **Concurrency Testing**: Multiple simultaneous missions
3. **Authentication & Rotation**: Token lifecycle management
4. **System Health**: Service availability and connectivity

**Run tests:**
```bash
./scripts/test_missions.sh
```

**Test options:**
```bash
./scripts/test_missions.sh --help     # Show help
./scripts/test_missions.sh --cleanup  # Clean up resources
```

### Manual Testing

#### Step-by-Step Manual Testing Guide

1. **Start the system:**
   ```bash
   cd mission-control
   docker-compose up -d --build
   ```

2. **Wait for services to be ready (about 30 seconds):**
   ```bash
   # Check all services are healthy
   docker-compose ps
   
   # Verify commander health
   curl http://localhost:8080/health
   ```

3. **Test Single Mission Flow:**
   ```bash
   # Create a reconnaissance mission
   RESPONSE=$(curl -s -X POST http://localhost:8080/api/v1/missions \
     -H "Content-Type: application/json" \
     -d '{
       "type": "reconnaissance",
       "priority": 8,
       "description": "Perimeter sweep of sector Alpha-7",
       "parameters": {
         "target": "sector-alpha-7",
         "duration": "45s"
       }
     }')
   
   echo "Mission created: $RESPONSE"
   
   # Extract mission ID (requires jq)
   MISSION_ID=$(echo $RESPONSE | jq -r '.mission_id')
   echo "Mission ID: $MISSION_ID"
   
   # Check initial status (should be QUEUED)
   curl -s http://localhost:8080/api/v1/missions/$MISSION_ID | jq '.'
   
   # Wait 5 seconds and check again (should be IN_PROGRESS)
   sleep 5
   curl -s http://localhost:8080/api/v1/missions/$MISSION_ID | jq '.'
   
   # Wait another 15 seconds and check final status (should be COMPLETED/FAILED)
   sleep 15
   curl -s http://localhost:8080/api/v1/missions/$MISSION_ID | jq '.'
   ```

4. **Test Different Mission Types:**
   ```bash
   # High-priority assault mission
   curl -X POST http://localhost:8080/api/v1/missions \
     -H "Content-Type: application/json" \
     -d '{
       "type": "assault",
       "priority": 10,
       "description": "Direct assault on enemy stronghold",
       "parameters": {"target": "facility-bravo", "team_size": "12"}
     }'
   
   # Stealth mission with deadline
   curl -X POST http://localhost:8080/api/v1/missions \
     -H "Content-Type: application/json" \
     -d '{
       "type": "stealth",
       "priority": 6,
       "description": "Covert infiltration mission",
       "deadline": "'$(date -u -d '+2 hours' +%Y-%m-%dT%H:%M:%SZ)'",
       "parameters": {"approach": "silent", "extraction": "planned"}
     }'
   
   # Rescue mission
   curl -X POST http://localhost:8080/api/v1/missions \
     -H "Content-Type: application/json" \
     -d '{
       "type": "rescue",
       "priority": 9,
       "description": "Extract captured personnel",
       "parameters": {"location": "grid-charlie-4", "personnel_count": "3"}
     }'
   ```

5. **List and Filter Missions:**
   ```bash
   # List all missions
   curl -s http://localhost:8080/api/v1/missions | jq '.'
   
   # Filter by status
   curl -s "http://localhost:8080/api/v1/missions?status=COMPLETED" | jq '.'
   curl -s "http://localhost:8080/api/v1/missions?status=IN_PROGRESS" | jq '.'
   
   # Limit results
   curl -s "http://localhost:8080/api/v1/missions?limit=5" | jq '.'
   ```

6. **Monitor Authentication Sessions:**
   ```bash
   # Check active soldier sessions
   curl -s http://localhost:8080/api/v1/auth/sessions | jq '.'
   
   # Use provided monitoring script for real-time auth monitoring
   chmod +x scripts/monitor_auth.sh
   ./scripts/monitor_auth.sh
   ```

7. **Monitor System Logs:**
   ```bash
   # Watch all services
   docker-compose logs -f
   
   # Watch specific services
   docker-compose logs -f commander
   docker-compose logs -f soldier-1
   
   # Filter for authentication events
   docker-compose logs -f | grep -i "auth\|token\|rotation"
   
   # Filter for mission events  
   docker-compose logs -f | grep -i "mission\|order\|status"
   ```

### Performance & Load Testing

#### Built-in Load Testing Script

The system includes a comprehensive load testing script:

```bash
# Run 100 missions load test
chmod +x scripts/load_test.sh
./scripts/load_test.sh 100

# Run with custom parameters
./scripts/load_test.sh 50 3  # 50 missions, 3 seconds delay
```

#### Manual Load Testing

1. **Concurrent Mission Creation (10 missions):**
   ```bash
   # Create missions concurrently to test worker pool
   for i in {1..10}; do
     curl -X POST http://localhost:8080/api/v1/missions \
       -H "Content-Type: application/json" \
       -d "{
         \"type\": \"patrol\",
         \"priority\": $((i % 10 + 1)),
         \"description\": \"Load test mission $i\",
         \"parameters\": {\"sector\": \"load-test-$i\"}
       }" &
   done
   wait
   
   echo "All missions submitted. Checking status..."
   sleep 2
   curl -s http://localhost:8080/api/v1/missions | jq '.total'
   ```

2. **High-Volume Load Test (100 missions):**
   ```bash
   # Test system under high load
   echo "Creating 100 missions..."
   START_TIME=$(date +%s)
   
   for i in {1..100}; do
     curl -s -X POST http://localhost:8080/api/v1/missions \
       -H "Content-Type: application/json" \
       -d "{
         \"type\": \"$([ $((i % 4)) -eq 0 ] && echo reconnaissance || [ $((i % 4)) -eq 1 ] && echo assault || [ $((i % 4)) -eq 2 ] && echo stealth || echo rescue)\",
         \"priority\": $((i % 10 + 1)),
         \"description\": \"High-volume test mission $i\"
       }" > /dev/null &
     
     # Batch requests to prevent overwhelming the system
     if [ $((i % 10)) -eq 0 ]; then
       wait
       echo "Created $i missions..."
     fi
   done
   wait
   
   END_TIME=$(date +%s)
   DURATION=$((END_TIME - START_TIME))
   
   echo "Load test completed in ${DURATION} seconds"
   echo "Checking final mission count..."
   curl -s http://localhost:8080/api/v1/missions | jq '.total'
   ```

3. **Sustained Load with Monitoring:**
   ```bash
   # Start monitoring in background
   ./scripts/monitor_auth.sh &
   MONITOR_PID=$!
   
   # Run sustained load
   echo "Starting sustained load test..."
   for batch in {1..5}; do
     echo "Batch $batch: Creating 20 missions..."
     for i in {1..20}; do
       curl -s -X POST http://localhost:8080/api/v1/missions \
         -H "Content-Type: application/json" \
         -d "{
           \"type\": \"patrol\",
           \"priority\": 5,
           \"description\": \"Sustained load batch $batch mission $i\"
         }" > /dev/null &
     done
     wait
     
     echo "Batch $batch completed. Waiting 10 seconds..."
     sleep 10
     
     # Check system health
     curl -s http://localhost:8080/health | jq '.status'
   done
   
   # Stop monitoring
   kill $MONITOR_PID 2>/dev/null
   echo "Sustained load test completed"
   ```

4. **Performance Metrics Collection:**
   ```bash
   # Collect system metrics during load test
   echo "Collecting performance metrics..."
   
   # System health before load
   echo "=== BEFORE LOAD ==="
   curl -s http://localhost:8080/health | jq '.'
   docker stats --no-stream
   
   # Start load test
   echo "=== DURING LOAD ==="
   for i in {1..50}; do
     curl -s -X POST http://localhost:8080/api/v1/missions \
       -H "Content-Type: application/json" \
       -d "{\"type\": \"reconnaissance\", \"priority\": 5, \"description\": \"Perf test $i\"}" > /dev/null &
   done &
   
   # Monitor during load
   sleep 2
   docker stats --no-stream
   curl -s http://localhost:8080/health | jq '.'
   
   wait  # Wait for all requests to complete
   
   # System health after load
   echo "=== AFTER LOAD ==="
   sleep 5
   curl -s http://localhost:8080/health | jq '.'
   docker stats --no-stream
   
   # Final mission counts
   echo "=== FINAL STATUS ==="
   curl -s http://localhost:8080/api/v1/missions | jq '{total, by_status: {queued: (.missions | map(select(.status == "QUEUED")) | length), in_progress: (.missions | map(select(.status == "IN_PROGRESS")) | length), completed: (.missions | map(select(.status == "COMPLETED")) | length), failed: (.missions | map(select(.status == "FAILED")) | length)}}'
   ```

#### Load Testing Results Analysis

After running load tests, analyze the results:

```bash
# Check mission distribution across workers
echo "=== MISSION DISTRIBUTION ==="
for worker in soldier-1 soldier-2 soldier-3; do
  echo "Worker $worker missions:"
  docker-compose logs $worker | grep -c "Mission.*IN_PROGRESS" || echo "0"
done

# Check authentication metrics
echo "=== AUTHENTICATION METRICS ==="
docker-compose logs commander | grep -c "token.*generated" || echo "0 tokens generated"
docker-compose logs commander | grep -c "token.*rotated" || echo "0 tokens rotated"

# Check error rates
echo "=== ERROR ANALYSIS ==="
docker-compose logs | grep -c "ERROR" || echo "0 errors"
docker-compose logs | grep -c "FAILED" || echo "0 failures"

# Performance indicators
echo "=== PERFORMANCE INDICATORS ==="
echo "RabbitMQ Management UI: http://localhost:15672 (admin/mission2024)"
echo "Check queue depths, message rates, and connection counts"
```

#### Expected Load Test Results

Under normal conditions, the system should handle:

- **Throughput**: 100+ missions/minute creation rate
- **Concurrency**: 15+ simultaneous mission executions (3 workers × 5 concurrent each)
- **Latency**: <100ms mission creation response time
- **Reliability**: >95% mission completion rate
- **Authentication**: Token rotation every 30 seconds without failures
- **Memory**: <200MB per service under load
- **Recovery**: Automatic retry and recovery from transient failures

#### Troubleshooting Load Test Issues

If load tests fail or perform poorly:

1. **Check container resources:**
   ```bash
   docker stats
   ```

2. **Verify RabbitMQ health:**
   ```bash
   curl -u admin:mission2024 http://localhost:15672/api/overview | jq '.queue_totals'
   ```

3. **Check for connection issues:**
   ```bash
   docker-compose logs | grep -i "connection\|timeout\|error"
   ```

4. **Monitor queue depths:**
   ```bash
   curl -u admin:mission2024 http://localhost:15672/api/queues | jq '.[] | {name: .name, messages: .messages}'
   ```

5. **Restart with clean state:**
   ```bash
   docker-compose down -v
   docker-compose up -d --build
   ```

## Development

### Project Structure

```
mission-control/
├── cmd/                    # Application entry points
│   ├── commander/          # Commander service main
│   └── soldier/            # Soldier worker main
├── internal/               # Private application code
│   ├── domain/             # Domain models and business logic
│   │   ├── auth/           # Authentication domain
│   │   └── mission/        # Mission domain
│   ├── application/        # Application layer
│   │   ├── handlers/       # HTTP handlers
│   │   └── services/       # Application services
│   ├── infrastructure/     # Infrastructure layer
│   │   ├── http/           # HTTP server and middleware
│   │   ├── logger/         # Logging infrastructure
│   │   ├── queue/          # Message queue clients
│   │   └── storage/        # Storage implementations
│   ├── soldier/            # Soldier worker implementation
│   └── config/             # Configuration management
├── scripts/                # Automation scripts
├── deployments/            # Deployment configurations
├── docs/                   # Additional documentation
├── Dockerfile.commander    # Commander container definition
├── Dockerfile.soldier      # Soldier container definition
├── docker-compose.yml      # Local development environment
├── go.mod                  # Go module definition
└── README.md               # This file
```

### Building from Source

1. **Install dependencies:**
   ```bash
   go mod download
   ```

2. **Build binaries:**
   ```bash
   go build -o bin/commander ./cmd/commander
   go build -o bin/soldier ./cmd/soldier
   ```

3. **Run locally (requires RabbitMQ):**
   ```bash
   # Start RabbitMQ
   docker run -d --name rabbitmq -p 5672:5672 -p 15672:15672 rabbitmq:3.12-management
   
   # Start commander
   ./bin/commander
   
   # Start soldier (in another terminal)
   ./bin/soldier
   ```

### Configuration

Services are configured via environment variables:

**Core Configuration:**
- `RABBITMQ_URL`: Message queue connection string
- `JWT_SECRET`: Secret for JWT token signing
- `LOG_LEVEL`: Logging level (debug, info, warn, error)
- `WORKER_POOL_SIZE`: Number of concurrent workers

**See docker-compose.yml for complete configuration examples.**

### Adding New Mission Types

1. **Update domain model** (`internal/domain/mission/mission.go`)
2. **Modify worker execution logic** (`internal/soldier/worker.go`)
3. **Update API documentation**
4. **Add test cases**

### Extending Storage

The system uses interface-based storage design:

1. **Implement storage interface** (`internal/infrastructure/storage/interfaces.go`)
2. **Update dependency injection** in main applications
3. **Add configuration options**

## AI Usage Policy

### AI Tools Used

This project was developed with assistance from Claude (Anthropic), an AI assistant. AI was used to:

**Architecture and Design:**
- System architecture design and technology selection rationale
- Domain-driven design pattern implementation
- Concurrency model design for Go-specific optimizations

**Code Generation:**
- Boilerplate code generation for handlers, services, and infrastructure
- Docker configuration and multi-stage build optimization
- Comprehensive test script development

**Problem Solving:**
- Go-specific concurrency patterns and best practices
- RabbitMQ integration patterns and error handling
- JWT authentication implementation with rotation logic

**Documentation:**
- API documentation structure and examples
- README organization and technical explanations
- Code comments and architectural decision documentation

### Human Oversight

All AI-generated code and recommendations were:

- ✅ **Reviewed and validated** by human developers
- ✅ **Tested thoroughly** through automated and manual testing
- ✅ **Customized and refined** to meet specific project requirements
- ✅ **Integrated thoughtfully** with overall system architecture

### Specific AI Contributions

1. **Design Patterns**: AI suggested DDD and CQRS patterns, which were evaluated and adapted for the specific use case
2. **Error Handling**: AI provided comprehensive error handling patterns, which were refined for production resilience
3. **Testing Strategy**: AI designed the multi-layered testing approach, customized for the specific system requirements
4. **Documentation**: AI structured the documentation, with human input on technical accuracy and completeness

### Learning and Adaptation

The AI assistance accelerated development by:
- Providing Go-specific best practices and idiomatic patterns
- Suggesting comprehensive error handling and logging strategies
- Designing production-ready Docker configurations
- Creating thorough test coverage and validation scripts

**Final Note**: While AI provided significant assistance, all architectural decisions, security considerations, and business logic were validated through human expertise and testing.

---

## License

This project is developed for educational and demonstration purposes.

## Contact

For questions about this implementation or to discuss military command and control systems, please refer to the project documentation or create an issue in the repository.
