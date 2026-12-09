package network

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path"
	"time"

	"github.com/WillcolsonRx/microcompute/pkg/sshutil"
	"github.com/pkg/sftp"
)

// Metrics represents measured or known network characteristics to a remote device.
// Unknown values keep Known=false rather than fabricating measurements.
type Metrics struct {
	Latency             time.Duration `json:"latency,omitempty"`
	LatencyKnown        bool          `json:"latency_known"`
	UploadBytesPerSec   float64       `json:"upload_bytes_per_sec,omitempty"`
	DownloadBytesPerSec float64       `json:"download_bytes_per_sec,omitempty"`
	BandwidthKnown      bool          `json:"bandwidth_known"`
	Transport           string        `json:"transport,omitempty"`
	ConnectedVia        string        `json:"connected_via,omitempty"`
}

// MeasureLatency performs a lightweight SSH keepalive round-trip probe.
func MeasureLatency(ctx context.Context, client sshutil.SSHClient) (time.Duration, error) {
	if client == nil {
		return 0, fmt.Errorf("nil SSH client")
	}
	type res struct {
		dur time.Duration
		err error
	}
	ch := make(chan res, 1)
	go func() {
		start := time.Now()
		_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
		ch <- res{dur: time.Since(start), err: err}
	}()
	select {
	case r := <-ch:
		return r.dur, r.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// MeasureSFTPThroughput transfers a synthetic payload of sizeBytes to remoteDir
// and downloads it back to measure sustained SFTP upload and download throughput.
func MeasureSFTPThroughput(ctx context.Context, sftpClient *sftp.Client, remoteDir string, sizeBytes int) (uploadBps, downloadBps float64, err error) {
	if sftpClient == nil {
		return 0, 0, fmt.Errorf("nil SFTP client")
	}
	if sizeBytes <= 0 {
		sizeBytes = 512 * 1024
	}
	if err := sftpClient.MkdirAll(remoteDir); err != nil {
		return 0, 0, fmt.Errorf("prepare remote benchmark dir: %w", err)
	}
	remoteFile := path.Join(remoteDir, fmt.Sprintf("mc-netbench-%d.bin", time.Now().UnixNano()))
	defer func() { _ = sftpClient.Remove(remoteFile) }()

	payload := bytes.Repeat([]byte("MCBENCH0"), sizeBytes/8+1)[:sizeBytes]

	// Upload measurement
	upStart := time.Now()
	wf, err := sftpClient.Create(remoteFile)
	if err != nil {
		return 0, 0, fmt.Errorf("create remote benchmark file: %w", err)
	}
	n, err := wf.Write(payload)
	closeErr := wf.Close()
	if err != nil {
		return 0, 0, fmt.Errorf("write remote benchmark file: %w", err)
	}
	if closeErr != nil {
		return 0, 0, fmt.Errorf("close remote benchmark file: %w", closeErr)
	}
	upDur := time.Since(upStart).Seconds()
	if upDur <= 0 {
		upDur = 0.0001
	}
	uploadBps = float64(n) / upDur

	if ctx.Err() != nil {
		return uploadBps, 0, ctx.Err()
	}

	// Download measurement
	downStart := time.Now()
	rf, err := sftpClient.Open(remoteFile)
	if err != nil {
		return uploadBps, 0, fmt.Errorf("open remote benchmark file: %w", err)
	}
	rn, err := io.Copy(io.Discard, rf)
	_ = rf.Close()
	if err != nil {
		return uploadBps, 0, fmt.Errorf("read remote benchmark file: %w", err)
	}
	downDur := time.Since(downStart).Seconds()
	if downDur <= 0 {
		downDur = 0.0001
	}
	downloadBps = float64(rn) / downDur
	return uploadBps, downloadBps, nil
}
