package healthip

import (
	"github.com/coredns/coredns/plugin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// healthyGauge tracks whether each IP is healthy (1) or not (0)
	healthyGauge = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: plugin.Namespace,
		Subsystem: "healthip",
		Name:      "ip_healthy",
		Help:      "Whether an IP address is healthy (1) or unhealthy (0).",
	}, []string{"ip"})

	// checksTotal counts total health checks performed
	checksTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: plugin.Namespace,
		Subsystem: "healthip",
		Name:      "checks_total",
		Help:      "Total number of health checks performed per IP.",
	}, []string{"ip"})

	// checkFailuresTotal counts failed health checks
	checkFailuresTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: plugin.Namespace,
		Subsystem: "healthip",
		Name:      "check_failures_total",
		Help:      "Total number of failed health checks per IP.",
	}, []string{"ip"})

	// filteredResponsesTotal counts responses where IPs were filtered
	filteredResponsesTotal = promauto.NewCounter(prometheus.CounterOpts{
		Namespace: plugin.Namespace,
		Subsystem: "healthip",
		Name:      "filtered_responses_total",
		Help:      "Total number of DNS responses where unhealthy IPs were filtered.",
	})

	// consecutiveFailuresGauge tracks consecutive failures per IP
	consecutiveFailuresGauge = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: plugin.Namespace,
		Subsystem: "healthip",
		Name:      "consecutive_failures",
		Help:      "Number of consecutive health check failures per IP.",
	}, []string{"ip"})
)

// updateMetrics updates Prometheus metrics for an IP status
func updateMetrics(status *IPStatus) {
	ip := status.IP

	// Update healthy gauge
	if status.Healthy {
		healthyGauge.WithLabelValues(ip).Set(1)
	} else {
		healthyGauge.WithLabelValues(ip).Set(0)
	}

	// Update check counters
	checksTotal.WithLabelValues(ip).Add(1)
	if !status.Healthy {
		checkFailuresTotal.WithLabelValues(ip).Add(1)
	}

	// Update consecutive failures
	consecutiveFailuresGauge.WithLabelValues(ip).Set(float64(status.ConsecutiveFails))
}
