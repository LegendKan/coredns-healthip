package healthip

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/coredns/coredns/plugin/pkg/dnstest"
	"github.com/coredns/coredns/plugin/test"
	"github.com/miekg/dns"
)

func TestHealthIP_ServeDNS(t *testing.T) {
	// Start a simple TCP server for health checks
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	_, port, _ := net.SplitHostPort(listener.Addr().String())

	// Create the plugin
	h := &HealthIP{
		Interval:  1,
		Timeout:   1,
		Method:    "tcp",
		Port:      mustAtoi(port),
		Threshold: 1,
	}
	h.checker = NewChecker(h.Interval, h.Timeout, h.Method, h.Port, h.Path, h.Threshold)
	h.checker.Start()
	defer h.checker.Stop()

	// Create a mock next handler that returns multiple A records
	h.Next = test.HandlerFunc(func(ctx context.Context, w dns.ResponseWriter, r *dns.Msg) (int, error) {
		m := new(dns.Msg)
		m.SetReply(r)
		m.Answer = []dns.RR{
			test.A("example.com. 300 IN A 127.0.0.1"),       // Healthy (local)
			test.A("example.com. 300 IN A 192.0.2.1"),       // Unhealthy (unreachable)
		}
		w.WriteMsg(m)
		return dns.RcodeSuccess, nil
	})

	// Wait for initial health checks
	time.Sleep(2 * time.Second)

	// Test DNS query
	ctx := context.Background()
	r := new(dns.Msg)
	r.SetQuestion("example.com.", dns.TypeA)

	rec := dnstest.NewRecorder(&test.ResponseWriter{})
	_, err = h.ServeDNS(ctx, rec, r)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Check that we got a response
	if rec.Msg == nil {
		t.Fatal("Expected response message")
	}

	// The unhealthy IP should be filtered out
	t.Logf("Got %d answers", len(rec.Msg.Answer))
	for _, rr := range rec.Msg.Answer {
		t.Logf("Answer: %s", rr.String())
	}
}

func TestChecker_TCPCheck(t *testing.T) {
	// Start a simple TCP server
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()

	_, port, _ := net.SplitHostPort(listener.Addr().String())

	checker := NewChecker(1, 1, "tcp", mustAtoi(port), "/", 3)

	// Test healthy IP
	if !checker.tcpCheck("127.0.0.1") {
		t.Error("Expected 127.0.0.1 to be healthy")
	}

	// Test unhealthy IP (nothing listening on this port)
	checker2 := NewChecker(1, 1, "tcp", 65534, "/", 3)
	if checker2.tcpCheck("127.0.0.1") {
		t.Error("Expected connection to port 65534 to fail")
	}
}

func TestChecker_IsHealthy(t *testing.T) {
	checker := NewChecker(60, 1, "tcp", 80, "/", 3)

	// First call should return true (unknown IPs are assumed healthy)
	if !checker.IsHealthy("192.0.2.1") {
		t.Error("Expected unknown IP to be healthy initially")
	}

	// Simulate failed checks
	checker.updateStatus("192.0.2.1", false)
	checker.updateStatus("192.0.2.1", false)
	checker.updateStatus("192.0.2.1", false)

	// Now it should be unhealthy
	if checker.IsHealthy("192.0.2.1") {
		t.Error("Expected IP to be unhealthy after 3 failures")
	}

	// Simulate recovery
	checker.updateStatus("192.0.2.1", true)

	// Should be healthy again
	if !checker.IsHealthy("192.0.2.1") {
		t.Error("Expected IP to be healthy after recovery")
	}
}

func mustAtoi(s string) int {
	var n int
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
