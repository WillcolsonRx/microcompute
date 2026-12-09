package transfer

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/microcompute/microcompute/internal/util"
	"github.com/pkg/sftp"
)

// DeclaredFile represents a validated local input or output path relative to workspace root.
type DeclaredFile struct {
	LocalAbs string
	RelPOSIX string
	IsDir    bool
	Size     int64
}

// TransferStats reports bytes moved and elapsed duration for an upload or download pass.
type TransferStats struct {
	Files    int
	Bytes    int64
	Duration time.Duration
}

// ResolveInputs validates all declared input paths against baseDir, checks sensitive-file rules,
// and computes total input bytes.
func ResolveInputs(baseDir string, inputs []string, allowSensitive bool) ([]DeclaredFile, int64, error) {
	resolved := make([]DeclaredFile, 0, len(inputs))
	var totalBytes int64

	for _, raw := range inputs {
		abs, rel, err := util.ValidateDeclaredPath(baseDir, raw)
		if err != nil {
			return nil, 0, err
		}
		if !allowSensitive {
			if sens, reason := util.IsSensitivePath(rel); sens {
				return nil, 0, fmt.Errorf("refusing to transfer sensitive path %q (%s); pass --allow-sensitive to override", raw, reason)
			}
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, 0, fmt.Errorf("declared input %q: %w", raw, err)
		}
		size := info.Size()
		if info.IsDir() {
			size, err = dirSize(abs)
			if err != nil {
				return nil, 0, fmt.Errorf("measure input directory %q: %w", raw, err)
			}
		}
		resolved = append(resolved, DeclaredFile{
			LocalAbs: abs,
			RelPOSIX: rel,
			IsDir:    info.IsDir(),
			Size:     size,
		})
		totalBytes += size
	}
	return resolved, totalBytes, nil
}

// ResolveOutputs validates all declared output paths against baseDir before execution.
func ResolveOutputs(baseDir string, outputs []string) ([]DeclaredFile, error) {
	resolved := make([]DeclaredFile, 0, len(outputs))
	for _, raw := range outputs {
		abs, rel, err := util.ValidateDeclaredPath(baseDir, raw)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, DeclaredFile{
			LocalAbs: abs,
			RelPOSIX: rel,
		})
	}
	return resolved, nil
}

func dirSize(rootDir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(rootDir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// StageInputs uploads only declared inputs into remoteJobDir via SFTP.
func StageInputs(ctx context.Context, client *sftp.Client, remoteJobDir string, inputs []DeclaredFile, allowSensitive bool) (TransferStats, error) {
	start := time.Now()
	stats := TransferStats{}
	if client == nil {
		return stats, fmt.Errorf("nil SFTP client")
	}
	if err := client.MkdirAll(remoteJobDir); err != nil {
		return stats, fmt.Errorf("create remote job directory %q: %w", remoteJobDir, err)
	}

	for _, item := range inputs {
		if ctx.Err() != nil {
			return stats, ctx.Err()
		}
		rel, err := util.ValidateRemoteRelativePath(item.RelPOSIX)
		if err != nil {
			return stats, err
		}
		if !item.IsDir {
			n, err := uploadOneFile(ctx, client, item.LocalAbs, path.Join(remoteJobDir, rel))
			if err != nil {
				return stats, err
			}
			stats.Files++
			stats.Bytes += n
			continue
		}
		err = filepath.WalkDir(item.LocalAbs, func(cur string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("refusing symlink %q inside staged directory", cur)
			}
			subRel, err := filepath.Rel(item.LocalAbs, cur)
			if err != nil {
				return err
			}
			subPOSIX := filepath.ToSlash(subRel)
			targetRel := rel
			if subPOSIX != "." {
				targetRel = path.Join(rel, subPOSIX)
			}
			if !allowSensitive {
				if sens, reason := util.IsSensitivePath(targetRel); sens {
					return fmt.Errorf("refusing to transfer sensitive path %q (%s); pass --allow-sensitive to override", targetRel, reason)
				}
			}
			remoteTarget := path.Join(remoteJobDir, targetRel)
			if d.IsDir() {
				return client.MkdirAll(remoteTarget)
			}
			n, err := uploadOneFile(ctx, client, cur, remoteTarget)
			if err != nil {
				return err
			}
			stats.Files++
			stats.Bytes += n
			return nil
		})
		if err != nil {
			return stats, err
		}
	}
	stats.Duration = time.Since(start)
	return stats, nil
}

// RetrieveOutputs downloads declared output files from remoteJobDir to validated local paths.
func RetrieveOutputs(ctx context.Context, client *sftp.Client, baseDir, remoteJobDir string, outputs []DeclaredFile) (TransferStats, error) {
	start := time.Now()
	stats := TransferStats{}
	if client == nil {
		return stats, fmt.Errorf("nil SFTP client")
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return stats, err
	}

	for _, item := range outputs {
		if ctx.Err() != nil {
			return stats, ctx.Err()
		}
		rel, err := util.ValidateRemoteRelativePath(item.RelPOSIX)
		if err != nil {
			return stats, err
		}
		remotePath := path.Join(remoteJobDir, rel)
		info, err := client.Stat(remotePath)
		if err != nil {
			return stats, fmt.Errorf("declared output %q missing on remote: %w", item.RelPOSIX, err)
		}
		if info.IsDir() {
			n, files, err := downloadDir(ctx, client, absBase, remotePath, item.LocalAbs)
			if err != nil {
				return stats, err
			}
			stats.Files += files
			stats.Bytes += n
			continue
		}
		n, err := downloadOneFile(ctx, client, absBase, remotePath, item.LocalAbs)
		if err != nil {
			return stats, err
		}
		stats.Files++
		stats.Bytes += n
	}
	stats.Duration = time.Since(start)
	return stats, nil
}

func uploadOneFile(ctx context.Context, client *sftp.Client, localPath, remotePath string) (int64, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err := client.MkdirAll(path.Dir(remotePath)); err != nil {
		return 0, fmt.Errorf("create remote parent dir for %q: %w", remotePath, err)
	}
	src, err := os.Open(localPath)
	if err != nil {
		return 0, fmt.Errorf("open local input %q: %w", localPath, err)
	}
	defer src.Close()

	dst, err := client.Create(remotePath)
	if err != nil {
		return 0, fmt.Errorf("create remote input %q: %w", remotePath, err)
	}
	n, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil {
		return n, fmt.Errorf("upload %q: %w", localPath, copyErr)
	}
	if closeErr != nil {
		return n, fmt.Errorf("close remote %q: %w", remotePath, closeErr)
	}
	return n, nil
}

func downloadDir(ctx context.Context, client *sftp.Client, absBase, remoteDir, localDir string) (int64, int, error) {
	if !isWithinBase(absBase, localDir) {
		return 0, 0, fmt.Errorf("output dir %q escapes workspace", localDir)
	}
	if err := os.MkdirAll(localDir, 0755); err != nil {
		return 0, 0, err
	}
	entries, err := client.ReadDir(remoteDir)
	if err != nil {
		return 0, 0, err
	}
	var totalBytes int64
	var totalFiles int
	for _, entry := range entries {
		if ctx.Err() != nil {
			return totalBytes, totalFiles, ctx.Err()
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return totalBytes, totalFiles, fmt.Errorf("refusing remote symlink %q in output", entry.Name())
		}
		if entry.Name() == "." || entry.Name() == ".." || strings.ContainsAny(entry.Name(), "/\\") {
			return totalBytes, totalFiles, fmt.Errorf("unsafe remote filename %q", entry.Name())
		}
		rChild := path.Join(remoteDir, entry.Name())
		lChild := filepath.Join(localDir, entry.Name())
		if entry.IsDir() {
			b, f, err := downloadDir(ctx, client, absBase, rChild, lChild)
			totalBytes += b
			totalFiles += f
			if err != nil {
				return totalBytes, totalFiles, err
			}
		} else {
			n, err := downloadOneFile(ctx, client, absBase, rChild, lChild)
			totalBytes += n
			totalFiles++
			if err != nil {
				return totalBytes, totalFiles, err
			}
		}
	}
	return totalBytes, totalFiles, nil
}

func downloadOneFile(ctx context.Context, client *sftp.Client, absBase, remotePath, localPath string) (int64, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if !isWithinBase(absBase, localPath) {
		return 0, fmt.Errorf("output path %q escapes workspace %q", localPath, absBase)
	}
	if err := os.MkdirAll(filepath.Dir(localPath), 0755); err != nil {
		return 0, fmt.Errorf("create output parent dir: %w", err)
	}
	src, err := client.Open(remotePath)
	if err != nil {
		return 0, fmt.Errorf("open remote output %q: %w", remotePath, err)
	}
	defer src.Close()

	tmpPath := localPath + ".mc.tmp"
	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return 0, fmt.Errorf("create local temp output %q: %w", tmpPath, err)
	}
	n, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return n, fmt.Errorf("download %q: %w", remotePath, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return n, fmt.Errorf("close local output %q: %w", tmpPath, closeErr)
	}
	if err := os.Rename(tmpPath, localPath); err != nil {
		_ = os.Remove(tmpPath)
		return n, fmt.Errorf("finalize local output %q: %w", localPath, err)
	}
	return n, nil
}

func isWithinBase(absBase, target string) bool {
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
