package network

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseTailscaleStatus(t *testing.T) {
	raw := []byte(`{
		"Peer": {
			"node1": {
				"HostName": "desktop",
				"DNSName": "desktop.tailnet.ts.net.",
				"TailscaleIPs": ["100.64.1.10"],
				"OS": "linux",
				"Online": true
			}
		}
	}`)
	peers, err := ParseTailscaleStatus(raw)
	require.NoError(t, err)
	require.Len(t, peers, 1)
	assert.Equal(t, "desktop", peers[0].HostName)
	assert.Equal(t, "desktop.tailnet.ts.net", peers[0].DNSName)
	assert.True(t, peers[0].Online)
}

func TestClassifyTransport(t *testing.T) {
	assert.Equal(t, "tailscale", ClassifyTransport("user@100.64.0.5"))
	assert.Equal(t, "tailscale", ClassifyTransport("user@desktop.tail123.ts.net"))
	assert.Equal(t, "ssh", ClassifyTransport("user@192.168.1.50:2222"))
}
