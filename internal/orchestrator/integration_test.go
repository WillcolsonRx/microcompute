package orchestrator

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/microcompute/microcompute/internal/config"
	"github.com/microcompute/microcompute/internal/history"
	"github.com/microcompute/microcompute/pkg/sshutil"
	"github.com/pkg/sftp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type testSSHServer struct {
	addr       string
	hostPubKey ssh.PublicKey
	clientKey  ssh.Signer
	rootDir    string
	ln         net.Listener
	wg         sync.WaitGroup
	fakeProbe  string
}

func startTestSSHServer(t testing.TB, fakeProbeOutput string) *testSSHServer {
	t.Helper()
	_, hostPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	require.NoError(t, err)

	_, clientPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	clientSigner, err := ssh.NewSignerFromKey(clientPriv)
	require.NoError(t, err)

	srvCfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if bytes.Equal(key.Marshal(), clientSigner.PublicKey().Marshal()) {
				return &ssh.Permissions{}, nil
			}
			return nil, fmt.Errorf("unauthorized key")
		},
	}
	srvCfg.AddHostKey(hostSigner)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	s := &testSSHServer{
		addr:       ln.Addr().String(),
		hostPubKey: hostSigner.PublicKey(),
		clientKey:  clientSigner,
		rootDir:    t.TempDir(),
		ln:         ln,
		fakeProbe:  fakeProbeOutput,
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.wg.Add(1)
			go func(nc net.Conn) {
				defer s.wg.Done()
				s.handleConn(nc, srvCfg)
			}(conn)
		}
	}()

	t.Cleanup(func() {
		_ = ln.Close()
		s.wg.Wait()
	})
	return s
}

func (s *testSSHServer) handleConn(nc net.Conn, cfg *ssh.ServerConfig) {
	defer nc.Close()
	sConn, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	defer sConn.Close()
	go func() {
		for req := range reqs {
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
		}
	}()
	for newChan := range chans {
		if newChan.ChannelType() != "session" {
			_ = newChan.Reject(ssh.UnknownChannelType, "unknown channel type")
			continue
		}
		ch, requests, err := newChan.Accept()
		if err != nil {
			continue
		}
		go s.handleSession(ch, requests)
	}
}

func (s *testSSHServer) handleSession(ch ssh.Channel, requests <-chan *ssh.Request) {
	defer ch.Close()
	for req := range requests {
		switch req.Type {
		case "subsystem":
			if len(req.Payload) >= 4 {
				n := binary.BigEndian.Uint32(req.Payload[:4])
				if string(req.Payload[4:4+n]) == "sftp" {
					_ = req.Reply(true, nil)
					srv, err := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(s.rootDir))
					if err == nil {
						_ = srv.Serve()
						_ = srv.Close()
					}
					return
				}
			}
			_ = req.Reply(false, nil)
		case "exec":
			if len(req.Payload) < 4 {
				_ = req.Reply(false, nil)
				return
			}
			n := binary.BigEndian.Uint32(req.Payload[:4])
			cmdLine := string(req.Payload[4 : 4+n])
			_ = req.Reply(true, nil)
			exitCode := s.execCommand(cmdLine, ch)
			var status [4]byte
			binary.BigEndian.PutUint32(status[:], uint32(exitCode))
			_, _ = ch.SendRequest("exit-status", false, status[:])
			return
		default:
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
}

func (s *testSSHServer) execCommand(cmdLine string, ch ssh.Channel) int {
	// 1. Hardware probe command
	if strings.Contains(cmdLine, "---MCSEP---") {
		_, _ = io.WriteString(ch, s.fakeProbe)
		return 0
	}
	// 2. Cleanup rm -rf
	if strings.HasPrefix(cmdLine, "rm -rf -- ") {
		target := strings.Trim(strings.TrimPrefix(cmdLine, "rm -rf -- "), "'")
		localTarget := s.mapRemotePath(target)
		_ = os.RemoveAll(localTarget)
		return 0
	}
	// 3. Remote benchmark dd/sha256sum simulation
	if strings.Contains(cmdLine, "dd if=/dev/zero") {
		_, _ = io.WriteString(ch, "1000000000 1050000000\n")
		return 0
	}
	// 4. Isolated job execution: cd '<jobdir>' && <quoted args...>
	if strings.HasPrefix(cmdLine, "cd '") {
		rest := strings.TrimPrefix(cmdLine, "cd '")
		idx := strings.Index(rest, "' && ")
		if idx > 0 {
			remoteDir := rest[:idx]
			jobCmd := rest[idx+5:]
			localJobDir := s.mapRemotePath(remoteDir)
			_ = os.MkdirAll(localJobDir, 0755)
			args := parseSingleQuotedArgs(jobCmd)
			if len(args) > 0 {
				// Built-in portable test workload handling so test works identically on Windows & Unix.
				if args[0] == "mc-copy-upper" && len(args) == 3 {
					raw, err := os.ReadFile(filepath.Join(localJobDir, args[1]))
					if err != nil {
						_, _ = io.WriteString(ch.Stderr(), err.Error())
						return 2
					}
					upper := strings.ToUpper(string(raw))
					if err := os.WriteFile(filepath.Join(localJobDir, args[2]), []byte(upper), 0644); err != nil {
						_, _ = io.WriteString(ch.Stderr(), err.Error())
						return 3
					}
					_, _ = fmt.Fprintf(ch, "processed %d bytes\n", len(raw))
					return 0
				}
				if args[0] == "mc-fail" {
					_, _ = io.WriteString(ch.Stderr(), "intentional failure\n")
					return 7
				}
				c := exec.Command(args[0], args[1:]...)
				c.Dir = localJobDir
				c.Stdout = ch
				c.Stderr = ch.Stderr()
				if err := c.Run(); err != nil {
					if ee, ok := err.(*exec.ExitError); ok {
						return ee.ExitCode()
					}
					return 127
				}
				return 0
			}
		}
	}
	if runtime.GOOS == "windows" {
		return 0
	}
	return 0
}

func (s *testSSHServer) mapRemotePath(remote string) string {
	cleaned := strings.TrimPrefix(remote, "/")
	return filepath.Join(s.rootDir, filepath.FromSlash(cleaned))
}

func parseSingleQuotedArgs(line string) []string {
	var args []string
	i := 0
	for i < len(line) {
		for i < len(line) && line[i] == ' ' {
			i++
		}
		if i >= len(line) {
			break
		}
		if line[i] == '\'' {
			i++
			var cur strings.Builder
			for i < len(line) {
				if line[i] == '\'' {
					if strings.HasPrefix(line[i:], "'\\''") {
						cur.WriteByte('\'')
						i += 4
						continue
					}
					i++
					break
				}
				cur.WriteByte(line[i])
				i++
			}
			args = append(args, cur.String())
		} else {
			j := i
			for j < len(line) && line[j] != ' ' {
				j++
			}
			args = append(args, line[i:j])
			i = j
		}
	}
	return args
}

type testDialer struct {
	addr           string
	clientSigner   ssh.Signer
	knownHostsPath string
}

func (d testDialer) Dial(_ string, timeout time.Duration) (sshutil.SSHClient, *ssh.Client, error) {
	hk, err := knownhosts.New(d.knownHostsPath)
	if err != nil {
		return nil, nil, err
	}
	cfg := &ssh.ClientConfig{
		User:            "tester",
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(d.clientSigner)},
		HostKeyCallback: hk,
		Timeout:         timeout,
	}
	raw, err := ssh.Dial("tcp", d.addr, cfg)
	if err != nil {
		return nil, nil, err
	}
	return &sshutil.Client{Client: raw, Host: "desktop", Address: d.addr}, raw, nil
}

func writeKnownHosts(t testing.TB, addr string, pub ssh.PublicKey) string {
	t.Helper()
	kh := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{addr}, pub) + "\n"
	require.NoError(t, os.WriteFile(kh, []byte(line), 0600))
	return kh
}

func TestEndToEndRemoteExecutionAndBenchmark(t *testing.T) {
	fakeProbe := "Linux x86_64\n---MCSEP---\ndesktop-srv\n---MCSEP---\n64\n---MCSEP---\n0.10 0.05 0.01\n---MCSEP---\nMemTotal: 131072000 kB\nMemAvailable: 98304000 kB\n---MCSEP---\nNVIDIA RTX 4090, 24564, 5\n"
	srv := startTestSSHServer(t, fakeProbe)
	kh := writeKnownHosts(t, srv.addr, srv.hostPubKey)

	cfg := config.DefaultGlobalConfig()
	cfg.Devices["desktop"] = config.Device{
		SSH:     []string{srv.addr},
		WorkDir: "jobs",
	}
	store, err := history.Open(filepath.Join(t.TempDir(), "stats.json"))
	require.NoError(t, err)

	eng := NewEngine(cfg, store, testDialer{
		addr:           srv.addr,
		clientSigner:   srv.clientKey,
		knownHostsPath: kh,
	})

	// 1. Run SFTP + latency + CPU benchmark against real SSH/SFTP server
	bench, err := eng.BenchmarkRemote(context.Background(), "desktop", 64*1024)
	require.NoError(t, err)
	assert.Greater(t, bench.UploadBytesPerSec, 0.0)
	assert.Greater(t, bench.DownloadBytesPerSec, 0.0)
	require.NoError(t, store.SaveBenchmark(bench))

	// 2. Stage declared input, run remote command, retrieve declared output, verify cleanup
	workDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "input.txt"), []byte("microcompute rocks"), 0644))

	var stdout, stderr bytes.Buffer
	outcome, err := eng.Run(context.Background(), RunRequest{
		WorkDir: workDir,
		Command: []string{"mc-copy-upper", "input.txt", "out.txt"},
		Inputs:  []string{"input.txt"},
		Outputs: []string{"out.txt"},
		Explain: true,
	}, &stdout, &stderr)
	require.NoError(t, err)
	assert.Equal(t, "desktop", outcome.ExecutedOn)
	assert.False(t, outcome.IsLocal)
	assert.Equal(t, 0, outcome.ExitCode)
	assert.Contains(t, stdout.String(), "processed 18 bytes")

	outData, err := os.ReadFile(filepath.Join(workDir, "out.txt"))
	require.NoError(t, err)
	assert.Equal(t, "MICROCOMPUTE ROCKS", string(outData))

	// Verify temporary remote job directory was cleaned up
	entries, err := os.ReadDir(filepath.Join(srv.rootDir, "jobs"))
	if err == nil {
		assert.Empty(t, entries)
	}

	// 3. Verify remote non-zero exit code is preserved and NOT silently retried locally
	stdout.Reset()
	stderr.Reset()
	failOutcome, err := eng.Run(context.Background(), RunRequest{
		WorkDir:      workDir,
		Command:      []string{"mc-fail"},
		PreferredDev: "desktop",
	}, &stdout, &stderr)
	require.NoError(t, err)
	assert.Equal(t, 7, failOutcome.ExitCode)
	assert.False(t, failOutcome.FallbackUsed)
	assert.Contains(t, stderr.String(), "intentional failure")
}

func TestEndToEndHostKeyMismatchRejectedAndPreExecFallback(t *testing.T) {
	srv := startTestSSHServer(t, "Linux x86_64\n---MCSEP---\nhost\n---MCSEP---\n32\n---MCSEP---\n0.1\n---MCSEP---\nMemTotal: 16384000 kB\nMemAvailable: 12000000 kB\n---MCSEP---\n")
	// Write a DIFFERENT host key to known_hosts to trigger strict host-key rejection!
	_, wrongPriv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	wrongSigner, err := ssh.NewSignerFromKey(wrongPriv)
	require.NoError(t, err)
	kh := writeKnownHosts(t, srv.addr, wrongSigner.PublicKey())

	cfg := config.DefaultGlobalConfig()
	cfg.Devices["desktop"] = config.Device{SSH: []string{srv.addr}, WorkDir: "jobs"}
	store, err := history.Open(filepath.Join(t.TempDir(), "stats.json"))
	require.NoError(t, err)

	eng := NewEngine(cfg, store, testDialer{
		addr:           srv.addr,
		clientSigner:   srv.clientKey,
		knownHostsPath: kh,
	})

	_, probed := eng.ProbeAll(context.Background(), "")
	defer CloseProbed(probed)
	require.Len(t, probed, 1)
	assert.False(t, probed[0].Profile.Available)
	assert.NotEmpty(t, probed[0].Profile.Error)

	// With local fallback enabled, plan/run safely selects local when remote fails host-key verification
	workDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	var cmd []string
	if runtime.GOOS == "windows" {
		cmd = []string{"cmd", "/C", "echo fallback-ok"}
	} else {
		cmd = []string{"echo", "fallback-ok"}
	}
	outcome, err := eng.Run(context.Background(), RunRequest{
		WorkDir: workDir,
		Command: cmd,
	}, &stdout, &stderr)
	require.NoError(t, err)
	assert.True(t, outcome.IsLocal)
	assert.Contains(t, stdout.String(), "fallback-ok")
}

func TestSecurityRejectsTraversalAndSensitiveInputs(t *testing.T) {
	workDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workDir, ".env"), []byte("SECRET=123"), 0600))

	cfg := config.DefaultGlobalConfig()
	eng := NewEngine(cfg, nil, nil)

	_, _, _, _, err := eng.BuildPlan(context.Background(), RunRequest{
		WorkDir: workDir,
		Command: []string{"echo", "hi"},
		Inputs:  []string{"../outside.txt"},
	})
	assert.Error(t, err)

	_, _, _, _, err = eng.BuildPlan(context.Background(), RunRequest{
		WorkDir: workDir,
		Command: []string{"echo", "hi"},
		Inputs:  []string{".env"},
	})
	assert.Error(t, err)

	// Explicitly allowed with AllowSensitive
	_, inputs, _, _, err := eng.BuildPlan(context.Background(), RunRequest{
		WorkDir:        workDir,
		Command:        []string{"echo", "hi"},
		Inputs:         []string{".env"},
		AllowSensitive: true,
	})
	require.NoError(t, err)
	assert.Len(t, inputs, 1)
}
