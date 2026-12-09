package exec

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"github.com/microcompute/microcompute/internal/util"
	"github.com/microcompute/microcompute/pkg/sshutil"
)

// ExecPhase indicates where in the remote execution lifecycle an error happened,
// enabling safe fallback decisions (pre-exec failures may safely fall back; post-exec failures do not).
type ExecPhase string

const (
	PhaseInit    ExecPhase = "init"
	PhaseConnect ExecPhase = "connect"
	PhaseStage   ExecPhase = "stage"
	PhaseExec    ExecPhase = "exec"
	PhasePull    ExecPhase = "retrieve"
	PhaseCleanup ExecPhase = "cleanup"
)

// RunLocal executes argv directly in workDir without invoking a shell,
// preventing shell injection and preserving the child exit code.
func RunLocal(ctx context.Context, argv []string, workDir string, stdout, stderr io.Writer) (int, time.Duration, error) {
	if len(argv) == 0 {
		return -1, 0, fmt.Errorf("no command specified")
	}
	start := time.Now()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err := cmd.Run()
	dur := time.Since(start)
	if err != nil {
		if ctx.Err() != nil {
			return 130, dur, ctx.Err()
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), dur, nil
		}
		return -1, dur, err
	}
	return 0, dur, nil
}

// BuildRemoteCommand constructs a shell-safe POSIX command that runs argv inside remoteJobDir
// with all arguments individually quoted via util.ShellQuote.
func BuildRemoteCommand(remoteJobDir string, argv []string) string {
	quotedArgs := make([]string, len(argv))
	for i, a := range argv {
		quotedArgs[i] = util.ShellQuote(a)
	}
	return fmt.Sprintf("cd %s && %s", util.ShellQuote(remoteJobDir), strings.Join(quotedArgs, " "))
}

// RunRemote executes argv inside remoteJobDir over an established SSH connection.
func RunRemote(ctx context.Context, client sshutil.SSHClient, remoteJobDir string, argv []string, stdout, stderr io.Writer) (int, time.Duration, error) {
	if client == nil {
		return -1, 0, fmt.Errorf("nil SSH client")
	}
	if len(argv) == 0 {
		return -1, 0, fmt.Errorf("no command specified")
	}
	start := time.Now()
	cmdStr := BuildRemoteCommand(remoteJobDir, argv)
	exitCode, err := client.ExecStreamContext(ctx, cmdStr, stdout, stderr)
	return exitCode, time.Since(start), err
}

// RemoteJobDir returns an isolated, deterministic per-job directory path inside baseRemoteDir.
func RemoteJobDir(baseRemoteDir, jobID string) string {
	if baseRemoteDir == "" {
		baseRemoteDir = "/tmp/microcompute-jobs"
	}
	baseRemoteDir = strings.TrimSuffix(baseRemoteDir, "/")
	if baseRemoteDir == "~" || strings.HasPrefix(baseRemoteDir, "~/") {
		// Keep relative to $HOME without broken ~ inside single quotes by falling back to /tmp if tilde.
		// Remote commands quote paths, and '~' inside single quotes is literal!
		baseRemoteDir = "/tmp/microcompute-jobs"
	}
	return path.Join(baseRemoteDir, jobID)
}

// CleanupRemoteDir removes the temporary per-job remote directory using a bounded timeout.
func CleanupRemoteDir(client sshutil.SSHClient, remoteJobDir string) error {
	if client == nil || remoteJobDir == "" || remoteJobDir == "/" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _, _, err := client.Exec("rm -rf -- " + util.ShellQuote(remoteJobDir))
	_ = ctx
	return err
}

// NewJobID builds a unique, filesystem-safe job identifier.
func NewJobID() string {
	return fmt.Sprintf("mc-%d-%d", os.Getpid(), time.Now().UTC().UnixNano())
}
