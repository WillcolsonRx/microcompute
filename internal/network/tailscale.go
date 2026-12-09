package network

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"time"
)

// TailscalePeer describes an online or known node discovered via the local tailscale CLI.
type TailscalePeer struct {
	HostName     string   `json:"hostname"`
	DNSName      string   `json:"dns_name"`
	TailscaleIPs []string `json:"tailscale_ips"`
	OS           string   `json:"os"`
	Online       bool     `json:"online"`
}

type tsStatusPayload struct {
	Peer map[string]struct {
		HostName     string   `json:"HostName"`
		DNSName      string   `json:"DNSName"`
		TailscaleIPs []string `json:"TailscaleIPs"`
		OS           string   `json:"OS"`
		Online       bool     `json:"Online"`
	} `json:"Peer"`
}

// DiscoverTailscalePeers queries `tailscale status --json` when available.
// Returns nil, nil cleanly if Tailscale is not installed or not running.
func DiscoverTailscalePeers(ctx context.Context) ([]TailscalePeer, error) {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return nil, nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(probeCtx, "tailscale", "status", "--json").Output()
	if err != nil {
		return nil, nil
	}
	return ParseTailscaleStatus(out)
}

// ParseTailscaleStatus parses `tailscale status --json` output.
func ParseTailscaleStatus(raw []byte) ([]TailscalePeer, error) {
	var payload tsStatusPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	peers := make([]TailscalePeer, 0, len(payload.Peer))
	for _, p := range payload.Peer {
		peers = append(peers, TailscalePeer{
			HostName:     p.HostName,
			DNSName:      strings.TrimSuffix(p.DNSName, "."),
			TailscaleIPs: p.TailscaleIPs,
			OS:           p.OS,
			Online:       p.Online,
		})
	}
	return peers, nil
}

// ClassifyTransport infers whether an SSH target string uses Tailscale (100.64.0.0/10 or *.ts.net)
// or standard LAN/SSH networking.
func ClassifyTransport(target string) string {
	host := target
	if idx := strings.LastIndex(host, "@"); idx >= 0 {
		host = host[idx+1:]
	}
	if idx := strings.Index(host, ":"); idx >= 0 {
		host = host[:idx]
	}
	if strings.HasSuffix(strings.ToLower(host), ".ts.net") || strings.HasPrefix(host, "100.") {
		return "tailscale"
	}
	return "ssh"
}
