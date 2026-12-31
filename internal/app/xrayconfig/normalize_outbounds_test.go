package xrayconfig

import (
	"encoding/json"
	"testing"
)

func TestNormalizeOutboundsJSONMatchesLiveNormalizationForWireGuard(t *testing.T) {
	raw := `[{
		"tag": "wg-main",
		"protocol": "wireguard",
		"proxySettings": {"tag": "relay"},
		"settings": {
			"secretKey": "PrivateKey = iJ2cBkrSGqRwIfYIDIxk7hr5RXfdR93MfJUL7yqkkH8=",
			"remoteDNS": ["1.1.1.1", "https://dns.google/dns-query"],
			"peers": [{
				"publicKey": "PublicKey = DGSYIcEKAUkA7HhzGSjxLZuV67BR3LeyU0BMLJzNVHQ=",
				"endpoint": " 162.159.192.1:2408 "
			}]
		}
	}]`

	normalized := NormalizeOutboundsJSON(raw, "26.10.17")
	var outbounds []map[string]any
	if err := json.Unmarshal([]byte(normalized), &outbounds); err != nil {
		t.Fatalf("unmarshal normalized outbounds: %v", err)
	}
	if len(outbounds) != 1 {
		t.Fatalf("expected 1 outbound, got %d", len(outbounds))
	}
	ob := outbounds[0]
	if _, exists := ob["proxySettings"]; exists {
		t.Fatalf("proxySettings should be migrated to dialerProxy on Xray 26.9.8+: %#v", ob)
	}
	stream, _ := ob["streamSettings"].(map[string]any)
	sockopt, _ := stream["sockopt"].(map[string]any)
	if sockopt["dialerProxy"] != "relay" {
		t.Fatalf("expected dialerProxy=relay, got %#v", ob)
	}
	settings, _ := ob["settings"].(map[string]any)
	if settings["secretKey"] != "iJ2cBkrSGqRwIfYIDIxk7hr5RXfdR93MfJUL7yqkkH8=" {
		t.Fatalf("secretKey was not cleaned: %#v", settings["secretKey"])
	}
	dnsList, _ := settings["remoteDNS"].([]any)
	if len(dnsList) != 1 || dnsList[0] != "1.1.1.1" {
		t.Fatalf("non-IP remoteDNS entry should be dropped on Xray 26.9.30+: %#v", settings["remoteDNS"])
	}
	peers, _ := settings["peers"].([]any)
	peer := peers[0].(map[string]any)
	if peer["publicKey"] != "DGSYIcEKAUkA7HhzGSjxLZuV67BR3LeyU0BMLJzNVHQ=" || peer["endpoint"] != "162.159.192.1:2408" {
		t.Fatalf("peer fields were not cleaned: %#v", peer)
	}
}
