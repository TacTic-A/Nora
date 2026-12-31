package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOutboundTestTypeKeepsWireguardLatencyAtAPILayer(t *testing.T) {
	// WireGuard latency tests are no longer downgraded unconditionally in the
	// HTTP API; capability-gated fallback for legacy nodes lives in
	// nodecontroller.effectiveNodeOutboundTestType so updated nodes run real
	// HTTP latency probes safely through the live Xray tunnel.
	if got := outboundTestType(map[string]any{"test_type": "latency"}); got != "latency" {
		t.Fatalf("outboundTestType(latency)=%q, want latency", got)
	}
	if got := outboundTestType(map[string]any{"test_type": "http"}); got != "latency" {
		t.Fatalf("outboundTestType(http)=%q, want latency", got)
	}
	if got := outboundTestType(map[string]any{"test_type": "icmp"}); got != "icmp" {
		t.Fatalf("outboundTestType(icmp)=%q, want icmp", got)
	}
	if got := outboundTestType(map[string]any{"test_type": "tcp"}); got != "tcp" {
		t.Fatalf("outboundTestType(tcp)=%q, want tcp", got)
	}
}

func TestValidateOutboundTestURL(t *testing.T) {
	for _, valid := range []string{
		"https://www.google.com/generate_204",
		"http://cp.cloudflare.com/",
		"https://1.1.1.1/cdn-cgi/trace",
	} {
		if err := validateOutboundTestURL(valid); err != nil {
			t.Errorf("validateOutboundTestURL(%q) unexpected error: %v", valid, err)
		}
	}
	for _, invalid := range []string{
		"",
		"file:///etc/passwd",
		"http://user:pass@example.com/",
		"http://localhost:8080/",
		"http://127.0.0.1:7050/",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/",
		"http://192.168.1.1/",
		"http://100.64.0.1/",
		"http://[::1]/",
	} {
		if err := validateOutboundTestURL(invalid); err == nil {
			t.Errorf("validateOutboundTestURL(%q) expected error, got nil", invalid)
		}
	}
}

func TestHandleOutboundTestRejectsSSRFURL(t *testing.T) {
	server := &Server{}
	payload := []byte(`{
		"target_id": "node:7",
		"test_type": "latency",
		"test_url": "http://169.254.169.254/latest/meta-data/",
		"outbound": "{\"tag\":\"wg-main\",\"protocol\":\"wireguard\",\"settings\":{\"peers\":[{\"endpoint\":\"1.1.1.1:2408\"}]}}",
		"allOutbounds": "[{\"tag\":\"wg-main\",\"protocol\":\"wireguard\",\"settings\":{\"peers\":[{\"endpoint\":\"1.1.1.1:2408\"}]}}]"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/panel/xray/testOutbound", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	server.handleOutboundTest(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "private, loopback, or reserved") {
		t.Fatalf("unexpected body=%s", rec.Body.String())
	}
}

