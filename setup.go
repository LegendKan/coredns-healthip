package healthip

import (
	"strconv"

	"github.com/coredns/caddy"
	"github.com/coredns/coredns/core/dnsserver"
	"github.com/coredns/coredns/plugin"
)

func init() {
	plugin.Register("healthip", setup)
}

func setup(c *caddy.Controller) error {
	h, err := parseHealthIP(c)
	if err != nil {
		return plugin.Error("healthip", err)
	}

	// Create the health checker
	h.checker = NewChecker(h.Interval, h.Timeout, h.Method, h.Port, h.Path, h.Threshold)

	// Register startup hook
	c.OnStartup(func() error {
		h.checker.Start()
		return nil
	})

	// Register shutdown hook
	c.OnShutdown(func() error {
		h.checker.Stop()
		return nil
	})

	// Add the plugin to the chain
	dnsserver.GetConfig(c).AddPlugin(func(next plugin.Handler) plugin.Handler {
		h.Next = next
		return h
	})

	return nil
}

func parseHealthIP(c *caddy.Controller) (*HealthIP, error) {
	h := &HealthIP{
		Interval:  10,    // Default: 10 seconds
		Timeout:   3,     // Default: 3 seconds
		Method:    "tcp", // Default: TCP check
		Port:      80,    // Default: port 80
		Path:      "/",   // Default: root path (for HTTP)
		Threshold: 3,     // Default: 3 consecutive failures
	}

	for c.Next() {
		// Parse arguments on the same line (if any)
		args := c.RemainingArgs()
		if len(args) > 0 {
			return nil, c.Errf("unexpected arguments: %v", args)
		}

		// Parse block configuration
		for c.NextBlock() {
			switch c.Val() {
			case "interval":
				if !c.NextArg() {
					return nil, c.ArgErr()
				}
				val, err := strconv.Atoi(c.Val())
				if err != nil {
					return nil, c.Errf("invalid interval value: %s", c.Val())
				}
				if val < 1 {
					return nil, c.Errf("interval must be at least 1 second")
				}
				h.Interval = val

			case "timeout":
				if !c.NextArg() {
					return nil, c.ArgErr()
				}
				val, err := strconv.Atoi(c.Val())
				if err != nil {
					return nil, c.Errf("invalid timeout value: %s", c.Val())
				}
				if val < 1 {
					return nil, c.Errf("timeout must be at least 1 second")
				}
				h.Timeout = val

			case "method":
				if !c.NextArg() {
					return nil, c.ArgErr()
				}
				method := c.Val()
				switch method {
				case "tcp", "icmp", "ping", "http", "https":
					h.Method = method
				default:
					return nil, c.Errf("invalid method: %s (valid: tcp, icmp, ping, http, https)", method)
				}

			case "port":
				if !c.NextArg() {
					return nil, c.ArgErr()
				}
				val, err := strconv.Atoi(c.Val())
				if err != nil {
					return nil, c.Errf("invalid port value: %s", c.Val())
				}
				if val < 1 || val > 65535 {
					return nil, c.Errf("port must be between 1 and 65535")
				}
				h.Port = val

			case "path":
				if !c.NextArg() {
					return nil, c.ArgErr()
				}
				h.Path = c.Val()

			case "threshold":
				if !c.NextArg() {
					return nil, c.ArgErr()
				}
				val, err := strconv.Atoi(c.Val())
				if err != nil {
					return nil, c.Errf("invalid threshold value: %s", c.Val())
				}
				if val < 1 {
					return nil, c.Errf("threshold must be at least 1")
				}
				h.Threshold = val

			default:
				return nil, c.Errf("unknown property: %s", c.Val())
			}
		}
	}

	return h, nil
}
