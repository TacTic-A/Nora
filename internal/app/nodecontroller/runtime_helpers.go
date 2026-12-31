package nodecontroller

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/norapanel/nora/internal/app/nodeclient"
	"github.com/norapanel/nora/internal/app/xrayconfig"
	nodev1 "github.com/norapanel/nora/internal/proto/node/v1"
)

func (c Controller) PublicIPs(ctx context.Context, req Request) (PublicIPsResult, error) {
	client, _, err := c.dial(ctx, req.NodeID)
	if err != nil {
		_ = c.repo.SetError(ctx, req.NodeID, err.Error())
		return PublicIPsResult{}, friendlyNodeError("public ips", req.NodeID, err)
	}
	res, err := client.Runtime().PublicIPs(ctx, &nodev1.PublicIPsRequest{})
	if err != nil {
		_ = c.repo.SetError(ctx, req.NodeID, err.Error())
		return PublicIPsResult{}, friendlyNodeError("public ips", req.NodeID, err)
	}
	return PublicIPsResult{IPv4: res.GetIpv4(), IPv6: res.GetIpv6()}, nil
}

func (c Controller) TestOutbound(ctx context.Context, req Request) (OutboundTestResult, error) {
	client, node, err := c.dial(ctx, req.NodeID)
	if err != nil {
		_ = c.repo.SetError(ctx, req.NodeID, err.Error())
		return OutboundTestResult{}, friendlyNodeError("test outbound", req.NodeID, err)
	}
	normalizedOutbounds := xrayconfig.NormalizeOutboundsJSON(req.AllOutboundsJSON, node.XrayVersion)
	testType := effectiveNodeOutboundTestType(
		req.OutboundTag,
		req.OutboundProtocol,
		normalizedOutbounds,
		req.OutboundTestType,
		client.Supports(nodeclient.CapabilitySafeWireGuardOutboundTest),
	)
	res, err := client.Runtime().TestOutbound(ctx, &nodev1.OutboundTestRequest{
		OperationId:      "test-outbound-" + strconv.FormatInt(req.NodeID, 10),
		OutboundTag:      strings.TrimSpace(req.OutboundTag),
		OutboundProtocol: strings.TrimSpace(req.OutboundProtocol),
		AllOutboundsJson: normalizedOutbounds,
		TestUrl:          strings.TrimSpace(req.OutboundTestURL),
		TestType:         testType,
	})
	if err != nil {
		_ = c.repo.SetError(ctx, req.NodeID, err.Error())
		return OutboundTestResult{}, friendlyNodeError("test outbound", req.NodeID, err)
	}
	return OutboundTestResult{
		Success:    res.GetSuccess(),
		Delay:      res.GetDelay(),
		StatusCode: res.GetStatusCode(),
		Error:      res.GetError(),
		TestType:   res.GetTestType(),
		Address:    res.GetAddress(),
		Port:       res.GetPort(),
		Output:     res.GetOutput(),
	}, nil
}

// effectiveNodeOutboundTestType allows full HTTP latency testing for WireGuard
// outbounds when the node advertises safe live-probe support. For older nodes
// without that capability, it keeps the legacy ICMP fallback so testing never
// starts a colliding second WireGuard session with the same private key.
func effectiveNodeOutboundTestType(outboundTag string, outboundProtocol string, allOutboundsJSON string, testType string, supportsSafeWG bool) string {
	normalizedType := strings.ToLower(strings.TrimSpace(testType))
	if normalizedType == "" || normalizedType == "http" {
		normalizedType = "latency"
	}
	if supportsSafeWG || normalizedType != "latency" {
		return normalizedType
	}
	if strings.EqualFold(strings.TrimSpace(outboundProtocol), "wireguard") && wireguardOutboundHasEndpoint(outboundTag, allOutboundsJSON) {
		return "icmp"
	}
	return normalizedType
}

func wireguardOutboundHasEndpoint(outboundTag string, allOutboundsJSON string) bool {
	var outbounds []map[string]any
	if err := json.Unmarshal([]byte(allOutboundsJSON), &outbounds); err != nil {
		return false
	}
	targetTag := strings.TrimSpace(outboundTag)
	for _, outbound := range outbounds {
		tag, _ := outbound["tag"].(string)
		if strings.TrimSpace(tag) != targetTag {
			continue
		}
		settings, _ := outbound["settings"].(map[string]any)
		if peers, ok := settings["peers"].([]any); ok {
			for _, item := range peers {
				peer, _ := item.(map[string]any)
				if ep, _ := peer["endpoint"].(string); strings.TrimSpace(ep) != "" {
					return true
				}
			}
		}
		if ep, _ := settings["endpoint"].(string); strings.TrimSpace(ep) != "" {
			return true
		}
	}
	return false
}

func (c Controller) TestRoute(ctx context.Context, req Request) (RouteTestResult, error) {
	client, node, err := c.dial(ctx, req.NodeID)
	if err != nil {
		_ = c.repo.SetError(ctx, req.NodeID, err.Error())
		return RouteTestResult{}, friendlyNodeError("test route", req.NodeID, err)
	}
	res, err := client.Runtime().TestRoute(ctx, &nodev1.RouteTestRequest{
		OperationId: "test-route-" + strconv.FormatInt(req.NodeID, 10),
		InboundTag:  strings.TrimSpace(req.RouteInboundTag),
		Domain:      strings.TrimSpace(req.RouteDomain),
		Ip:          strings.TrimSpace(req.RouteIP),
		Port:        req.RoutePort,
		Network:     strings.TrimSpace(req.RouteNetwork),
		Protocol:    strings.TrimSpace(req.RouteProtocol),
		Email:       strings.TrimSpace(req.RouteEmail),
		ConfigJson:  xrayconfig.AdaptConfigOutboundsJSON(req.RouteConfigJSON, node.XrayVersion),
		TestUrl:     strings.TrimSpace(req.RouteTestURL),
	})
	if err != nil {
		_ = c.repo.SetError(ctx, req.NodeID, err.Error())
		return RouteTestResult{}, friendlyNodeError("test route", req.NodeID, err)
	}
	if !res.GetSuccess() && strings.TrimSpace(res.GetError()) == "" {
		return RouteTestResult{Error: "Node update is required for practical route tests"}, nil
	}
	traffic := make([]OutboundTraffic, 0, len(res.GetOutboundTraffic()))
	for _, item := range res.GetOutboundTraffic() {
		traffic = append(traffic, OutboundTraffic{
			Tag:  item.GetTag(),
			Up:   item.GetUp(),
			Down: item.GetDown(),
		})
	}
	return RouteTestResult{
		Matched:         res.GetMatched(),
		OutboundTag:     res.GetOutboundTag(),
		GroupTags:       res.GetGroupTags(),
		Success:         res.GetSuccess(),
		Delay:           res.GetDelay(),
		StatusCode:      res.GetStatusCode(),
		OutboundTraffic: traffic,
		Error:           res.GetError(),
	}, nil
}
