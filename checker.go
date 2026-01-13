package healthip

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	probing "github.com/prometheus-community/pro-bing"
)

// IPStatus represents the health status of an IP address.
type IPStatus struct {
	IP               string
	Healthy          bool
	LastCheck        time.Time
	LastHealthy      time.Time
	ConsecutiveFails int
	ConsecutiveOK    int
	TotalChecks      int64
	TotalFailures    int64
}

// Checker performs periodic health checks on IP addresses.
type Checker struct {
	interval  time.Duration
	timeout   time.Duration
	method    string
	port      int
	path      string
	threshold int

	mu       sync.RWMutex
	statuses map[string]*IPStatus
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

// NewChecker creates a new health checker.
func NewChecker(interval, timeout int, method string, port int, path string, threshold int) *Checker {
	if threshold <= 0 {
		threshold = 3
	}
	if path == "" {
		path = "/"
	}

	c := &Checker{
		interval:  time.Duration(interval) * time.Second,
		timeout:   time.Duration(timeout) * time.Second,
		method:    method,
		port:      port,
		path:      path,
		threshold: threshold,
		statuses:  make(map[string]*IPStatus),
		stopCh:    make(chan struct{}),
	}
	return c
}

// Start begins the background health checking routine.
func (c *Checker) Start() {
	c.wg.Add(1)
	go c.run()
	log.Infof("Health checker started (interval=%s, timeout=%s, method=%s, port=%d, threshold=%d)",
		c.interval, c.timeout, c.method, c.port, c.threshold)
}

// Stop stops the health checker.
func (c *Checker) Stop() {
	close(c.stopCh)
	c.wg.Wait()
	log.Info("Health checker stopped")
}

// run is the main loop for health checking.
func (c *Checker) run() {
	defer c.wg.Done()

	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.checkAll()
		case <-c.stopCh:
			return
		}
	}
}

// checkAll performs health checks on all known IPs.
func (c *Checker) checkAll() {
	c.mu.RLock()
	ips := make([]string, 0, len(c.statuses))
	for ip := range c.statuses {
		ips = append(ips, ip)
	}
	c.mu.RUnlock()

	// Check all IPs concurrently
	var wg sync.WaitGroup
	for _, ip := range ips {
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			healthy := c.checkIP(ip)
			c.updateStatus(ip, healthy)
		}(ip)
	}
	wg.Wait()
}

// checkIP performs a health check on a single IP.
func (c *Checker) checkIP(ip string) bool {
	switch c.method {
	case "tcp":
		return c.tcpCheck(ip)
	case "icmp", "ping":
		return c.icmpCheck(ip)
	case "http":
		return c.httpCheck(ip)
	case "https":
		return c.httpsCheck(ip)
	default:
		return c.tcpCheck(ip)
	}
}

// tcpCheck performs a TCP connection check.
func (c *Checker) tcpCheck(ip string) bool {
	addr := net.JoinHostPort(ip, fmt.Sprintf("%d", c.port))
	conn, err := net.DialTimeout("tcp", addr, c.timeout)
	if err != nil {
		log.Debugf("TCP check failed for %s:%d: %v", ip, c.port, err)
		return false
	}
	conn.Close()
	return true
}

// icmpCheck performs an ICMP ping check.
func (c *Checker) icmpCheck(ip string) bool {
	pinger, err := probing.NewPinger(ip)
	if err != nil {
		log.Debugf("Failed to create pinger for %s: %v", ip, err)
		return false
	}

	pinger.Count = 1
	pinger.Timeout = c.timeout
	pinger.SetPrivileged(true) // Requires root or CAP_NET_RAW

	err = pinger.Run()
	if err != nil {
		log.Debugf("Ping failed for %s: %v", ip, err)
		return false
	}

	stats := pinger.Statistics()
	return stats.PacketsRecv > 0
}

// httpCheck performs an HTTP health check.
func (c *Checker) httpCheck(ip string) bool {
	return c.doHTTPCheck(ip, "http")
}

// httpsCheck performs an HTTPS health check.
func (c *Checker) httpsCheck(ip string) bool {
	return c.doHTTPCheck(ip, "https")
}

// doHTTPCheck performs the actual HTTP/HTTPS check.
func (c *Checker) doHTTPCheck(ip string, scheme string) bool {
	client := &http.Client{
		Timeout: c.timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // Don't follow redirects
		},
	}

	url := fmt.Sprintf("%s://%s:%d%s", scheme, ip, c.port, c.path)
	resp, err := client.Get(url)
	if err != nil {
		log.Debugf("HTTP check failed for %s: %v", url, err)
		return false
	}
	defer resp.Body.Close()

	// Drain body to reuse connection
	io.Copy(io.Discard, resp.Body)

	// Consider 2xx and 3xx as healthy
	return resp.StatusCode >= 200 && resp.StatusCode < 400
}

// updateStatus updates the health status of an IP.
func (c *Checker) updateStatus(ip string, healthy bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	status, exists := c.statuses[ip]
	if !exists {
		status = &IPStatus{
			IP:      ip,
			Healthy: true,
		}
		c.statuses[ip] = status
	}

	status.LastCheck = time.Now()
	status.TotalChecks++

	if healthy {
		status.ConsecutiveOK++
		status.ConsecutiveFails = 0
		status.LastHealthy = time.Now()

		if !status.Healthy && status.ConsecutiveOK >= 1 {
			log.Infof("IP %s is now HEALTHY", ip)
			status.Healthy = true
		}
	} else {
		status.ConsecutiveFails++
		status.ConsecutiveOK = 0
		status.TotalFailures++

		if status.ConsecutiveFails >= c.threshold {
			if status.Healthy {
				log.Warningf("IP %s marked UNHEALTHY after %d consecutive failures", ip, c.threshold)
				status.Healthy = false
			}
		}
	}

	// Update Prometheus metrics
	updateMetrics(status)
}

// IsHealthy checks if an IP is healthy.
// If the IP is not yet known, it's added to the check list and assumed healthy.
func (c *Checker) IsHealthy(ip string) bool {
	c.mu.Lock()
	status, exists := c.statuses[ip]
	if !exists {
		// First time seeing this IP - add to monitoring and assume healthy
		status = &IPStatus{
			IP:          ip,
			Healthy:     true,
			LastCheck:   time.Now(),
			LastHealthy: time.Now(),
		}
		c.statuses[ip] = status
		c.mu.Unlock()

		// Perform initial check asynchronously
		go func() {
			healthy := c.checkIP(ip)
			c.updateStatus(ip, healthy)
		}()

		return true
	}
	healthy := status.Healthy
	c.mu.Unlock()

	return healthy
}

// GetStatus returns the status of an IP (for debugging/monitoring).
func (c *Checker) GetStatus(ip string) *IPStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if status, exists := c.statuses[ip]; exists {
		// Return a copy
		s := *status
		return &s
	}
	return nil
}

// GetAllStatuses returns all IP statuses (for debugging/monitoring).
func (c *Checker) GetAllStatuses() []*IPStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()

	statuses := make([]*IPStatus, 0, len(c.statuses))
	for _, status := range c.statuses {
		s := *status
		statuses = append(statuses, &s)
	}
	return statuses
}
