// Package healthip implements a CoreDNS plugin that performs health checks
// on IP addresses and filters unhealthy ones from DNS responses.
package healthip

import (
	"context"
	"sync"

	"github.com/coredns/coredns/plugin"
	"github.com/coredns/coredns/plugin/pkg/fall"
	clog "github.com/coredns/coredns/plugin/pkg/log"
	"github.com/miekg/dns"
)

var log = clog.NewWithPlugin("healthip")

// HealthIP is a plugin that filters unhealthy IPs from DNS responses.
type HealthIP struct {
	Next plugin.Handler
	Fall fall.F

	// Configuration
	Interval  int    // Health check interval in seconds
	Timeout   int    // Health check timeout in seconds
	Method    string // Health check method: tcp, icmp, http
	Port      int    // TCP/HTTP port to check
	Path      string // HTTP path to check (for http method)
	Threshold int    // Number of consecutive failures before marking unhealthy

	// Internal state
	checker *Checker
	mu      sync.RWMutex
}

// Name implements the plugin.Handler interface.
func (h *HealthIP) Name() string { return "healthip" }

// ServeDNS implements the plugin.Handler interface.
func (h *HealthIP) ServeDNS(ctx context.Context, w dns.ResponseWriter, r *dns.Msg) (int, error) {
	// Wrap the ResponseWriter to intercept and filter the response
	wrappedWriter := &ResponseFilterWriter{
		ResponseWriter: w,
		healthip:       h,
		request:        r,
	}
	return plugin.NextOrFailure(h.Name(), h.Next, ctx, wrappedWriter, r)
}

// ResponseFilterWriter wraps dns.ResponseWriter to filter unhealthy IPs.
type ResponseFilterWriter struct {
	dns.ResponseWriter
	healthip *HealthIP
	request  *dns.Msg
}

// WriteMsg filters unhealthy IPs from the response before writing.
func (w *ResponseFilterWriter) WriteMsg(res *dns.Msg) error {
	if res == nil {
		return w.ResponseWriter.WriteMsg(res)
	}

	// Only filter A and AAAA responses
	if len(res.Answer) == 0 {
		return w.ResponseWriter.WriteMsg(res)
	}

	filtered := w.filterResponse(res)
	return w.ResponseWriter.WriteMsg(filtered)
}

// filterResponse removes unhealthy A/AAAA records from the response.
func (w *ResponseFilterWriter) filterResponse(msg *dns.Msg) *dns.Msg {
	if w.healthip.checker == nil {
		return msg
	}

	var healthyAnswers []dns.RR
	var removedIPs []string

	for _, rr := range msg.Answer {
		ip := ""
		switch r := rr.(type) {
		case *dns.A:
			ip = r.A.String()
		case *dns.AAAA:
			ip = r.AAAA.String()
		default:
			// Keep non-A/AAAA records as-is
			healthyAnswers = append(healthyAnswers, rr)
			continue
		}

		// Check if IP is healthy
		if ip != "" {
			if w.healthip.checker.IsHealthy(ip) {
				healthyAnswers = append(healthyAnswers, rr)
			} else {
				removedIPs = append(removedIPs, ip)
			}
		}
	}

	// Fallback: if all IPs are unhealthy, return original response
	// This prevents complete service outage
	if len(healthyAnswers) == 0 && len(msg.Answer) > 0 {
		log.Warningf("All %d IPs unhealthy for query, returning original response as fallback",
			len(msg.Answer))
		return msg
	}

	if len(removedIPs) > 0 {
		log.Infof("Filtered %d unhealthy IPs: %v", len(removedIPs), removedIPs)
	}

	// Reduce TTL for filtered responses to allow faster recovery
	for _, rr := range healthyAnswers {
		if rr.Header().Ttl > 30 {
			rr.Header().Ttl = 30
		}
	}

	msg.Answer = healthyAnswers
	return msg
}

// Ready implements the ready.Readiness interface.
func (h *HealthIP) Ready() bool {
	return h.checker != nil
}
