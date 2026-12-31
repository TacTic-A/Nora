package nodecontroller

import "testing"

func TestEffectiveNodeOutboundTestTypeForWireGuard(t *testing.T) {
	outboundsJSON := `[{"tag":"wg-main","protocol":"wireguard","settings":{"peers":[{"endpoint":"162.159.192.1:2408"}]}}]`

	if got := effectiveNodeOutboundTestType("wg-main", "wireguard", outboundsJSON, "latency", true); got != "latency" {
		t.Fatalf("safe-capable node must run latency test for WireGuard, got %q", got)
	}
	if got := effectiveNodeOutboundTestType("wg-main", "wireguard", outboundsJSON, "", true); got != "latency" {
		t.Fatalf("safe-capable node default test must stay latency for WireGuard, got %q", got)
	}
	if got := effectiveNodeOutboundTestType("wg-main", "wireguard", outboundsJSON, "latency", false); got != "icmp" {
		t.Fatalf("legacy node without safe capability must fall back to icmp for WireGuard, got %q", got)
	}
	if got := effectiveNodeOutboundTestType("wg-main", "wireguard", outboundsJSON, "tcp", false); got != "tcp" {
		t.Fatalf("explicit tcp test must not change, got %q", got)
	}
	if got := effectiveNodeOutboundTestType("wg-main", "wireguard", `[{"tag":"wg-main","protocol":"wireguard","settings":{}}]`, "latency", false); got != "latency" {
		t.Fatalf("endpoint-less WireGuard must not fall back to icmp, got %q", got)
	}
	if got := effectiveNodeOutboundTestType("vless-1", "vless", `[{"tag":"vless-1","protocol":"vless"}]`, "latency", false); got != "latency" {
		t.Fatalf("non-WireGuard outbound must stay latency, got %q", got)
	}
}
