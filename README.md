# coredns-healthip

A CoreDNS plugin that performs health checks on IP addresses and automatically filters unhealthy ones from DNS responses.

## Features

- 🔍 **Multiple Health Check Methods**: TCP, ICMP (ping), HTTP, HTTPS
- ⚡ **Automatic Filtering**: Removes unhealthy IPs from DNS responses in real-time
- 📊 **Prometheus Metrics**: Built-in monitoring and alerting support
- 🛡️ **Fallback Protection**: Returns all IPs if all become unhealthy (prevents total outage)
- 🔄 **Automatic Recovery**: IPs are automatically restored when they become healthy again
- ⚙️ **Configurable Thresholds**: Customize failure thresholds and check intervals

## Installation

### Option 1: Build with CoreDNS

1. Clone CoreDNS:
```bash
git clone https://github.com/coredns/coredns
cd coredns
```

2. Add the plugin to `plugin.cfg` (after `file` plugin):
```
healthip:github.com/yourname/coredns-healthip
```

3. Build:
```bash
go generate
go build
```

### Option 2: Using Docker

```bash
docker build -t coredns-healthip .
```

## Configuration

### Syntax

```
healthip {
    interval SECONDS
    timeout SECONDS
    method METHOD
    port PORT
    path PATH
    threshold NUMBER
}
```

### Parameters

| Parameter | Default | Description |
|-----------|---------|-------------|
| `interval` | 10 | Health check interval in seconds |
| `timeout` | 3 | Health check timeout in seconds |
| `method` | tcp | Check method: `tcp`, `icmp`, `ping`, `http`, `https` |
| `port` | 80 | Port to check (for tcp/http/https) |
| `path` | / | URL path (for http/https method) |
| `threshold` | 3 | Consecutive failures before marking unhealthy |

### Example Corefile

```
example.com:53 {
    file /etc/coredns/db.example.com
    
    healthip {
        interval 10
        timeout 3
        method tcp
        port 80
        threshold 3
    }
    
    log
    errors
}

# Prometheus metrics endpoint
.:9153 {
    prometheus
}
```

### Zone File Example

```
$ORIGIN example.com.
$TTL 60

@       IN  SOA ns1.example.com. admin.example.com. (
            2024011301  ; Serial
            3600        ; Refresh
            600         ; Retry
            86400       ; Expire
            60          ; Minimum TTL
        )

@       IN  NS  ns1.example.com.

; Multiple IPs - unhealthy ones will be filtered automatically
www     IN  A   192.168.1.10
www     IN  A   192.168.1.11
www     IN  A   192.168.1.12

api     IN  A   10.0.0.1
api     IN  A   10.0.0.2
```

## Health Check Methods

### TCP Check
Attempts to establish a TCP connection to the specified port.
```
healthip {
    method tcp
    port 80
}
```

### ICMP/Ping Check
Sends ICMP echo requests (requires root or `CAP_NET_RAW`).
```
healthip {
    method icmp
}
```

**Note**: For ICMP to work, run CoreDNS as root or set capabilities:
```bash
sudo setcap cap_net_raw+ep /path/to/coredns
```

### HTTP/HTTPS Check
Performs HTTP GET request and checks for 2xx/3xx response.
```
healthip {
    method http
    port 8080
    path /health
}
```

## Prometheus Metrics

| Metric | Type | Description |
|--------|------|-------------|
| `coredns_healthip_ip_healthy` | Gauge | 1 if IP is healthy, 0 if unhealthy |
| `coredns_healthip_checks_total` | Counter | Total health checks per IP |
| `coredns_healthip_check_failures_total` | Counter | Total failed checks per IP |
| `coredns_healthip_filtered_responses_total` | Counter | Responses with filtered IPs |
| `coredns_healthip_consecutive_failures` | Gauge | Current consecutive failures per IP |

### Example Prometheus Alert

```yaml
groups:
  - name: coredns-healthip
    rules:
      - alert: DNSIPUnhealthy
        expr: coredns_healthip_ip_healthy == 0
        for: 1m
        labels:
          severity: warning
        annotations:
          summary: "DNS IP {{ $labels.ip }} is unhealthy"
```

## Behavior

### Initial State
- Unknown IPs are assumed healthy on first query
- Health check is triggered immediately for new IPs
- IPs are marked unhealthy only after reaching the failure threshold

### Fallback Protection
If ALL IPs for a domain become unhealthy, the plugin returns the original response instead of an empty one. This prevents complete service outage during temporary issues.

### TTL Reduction
When unhealthy IPs are filtered, the TTL of remaining records is reduced to 30 seconds (if higher) to allow faster recovery detection by clients.

## Testing

```bash
# Start CoreDNS
./coredns -conf Corefile

# Query DNS
dig @127.0.0.1 www.example.com

# Check metrics
curl -s http://localhost:9153/metrics | grep healthip

# Watch logs for health status changes
./coredns -conf Corefile 2>&1 | grep healthip
```

## Development

```bash
# Run tests
go test -v ./...

# Build
go build ./...
```

## Use
### docker
```bash
cd coredns-healthip

# 构建镜像
docker build -t coredns-healthip .

# 运行
docker run -d -p 53:53/udp -p 53:53 -p 9153:9153 \
  -v $(pwd)/example:/etc/coredns \
  coredns-healthip
```

### Makefile
```bash
cd H:\source\coredns-healthip

# 构建（会自动下载 CoreDNS 并编译）
make build

# 运行
./coredns-coredns-healthip -conf example/Corefile
```

## License

Apache License 2.0
