package installer

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Scope selects per-user (no admin required) or machine-wide installation.
type Scope string

const (
	ScopeUser    Scope = "user"
	ScopeMachine Scope = "machine"
)

// Options configures an install or uninstall operation.
type Options struct {
	Version          string
	Scope            Scope
	InstallDir       string
	AddToPath        bool
	CreateShortcut   bool
	RunInitAutoAdd   bool
	InstallPSComp    bool
	PayloadBinary    []byte
	SelfBinaryPath   string
	BroadcastEnvFunc func()
	DoctorTimeout    time.Duration
}

// ProgressEvent reports step-by-step progress to the GUI or silent runner.
type ProgressEvent struct {
	Percent int
	Message string
}

// DoctorItem mirrors diagnostic output from `microcompute doctor --json`.
type DoctorItem struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

// InstallResult summarizes the completed installation.
type InstallResult struct {
	InstallDir     string
	BinaryPath     string
	UninstallPath  string
	PathUpdated    bool
	InitOutput     string
	DoctorChecks   []DoctorItem
	ShortcutPath   string
	CompletionPath string
}

// EnvStore abstracts Windows Registry Environment + Uninstall metadata for safe unit testing.
type EnvStore interface {
	GetPath(scope Scope) (string, error)
	SetPath(scope Scope, val string) error
	BroadcastEnvChange()
	WriteUninstallEntry(scope Scope, meta UninstallMeta) error
	ReadUninstallEntry(scope Scope) (UninstallMeta, bool, error)
	DeleteUninstallEntry(scope Scope) error
}

// UninstallMeta stores Add/Remove Programs metadata.
type UninstallMeta struct {
	DisplayName     string
	DisplayVersion  string
	Publisher       string
	URLInfoAbout    string
	DisplayIcon     string
	UninstallString string
	InstallLocation string
	EstimatedSizeKB uint32
}

// DefaultInstallDir returns the standard installation path for the given scope.
func DefaultInstallDir(scope Scope) string {
	if scope == ScopeMachine {
		pf := os.Getenv("ProgramFiles")
		if pf == "" {
			pf = `C:\Program Files`
		}
		return filepath.Join(pf, "MicroCompute")
	}
	localApp := os.Getenv("LOCALAPPDATA")
	if localApp == "" {
		if home, err := os.UserHomeDir(); err == nil {
			localApp = filepath.Join(home, "AppData", "Local")
		}
	}
	return filepath.Join(localApp, "Programs", "MicroCompute")
}

// AppendPathEntry appends dir to a semicolon-separated Windows PATH string if not already present.
// Preserves original entry order and %VAR% unexpanded tokens; returns (newPath, changed).
func AppendPathEntry(existing, dir string) (string, bool) {
	normTarget := normalizePathEntry(dir)
	if normTarget == "" {
		return existing, false
	}
	var kept []string
	for _, part := range strings.Split(existing, ";") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		if normalizePathEntry(trimmed) == normTarget {
			return existing, false
		}
		kept = append(kept, trimmed)
	}
	kept = append(kept, filepath.Clean(dir))
	return strings.Join(kept, ";"), true
}

// RemovePathEntry removes dir from a semicolon-separated Windows PATH string.
func RemovePathEntry(existing, dir string) (string, bool) {
	normTarget := normalizePathEntry(dir)
	if normTarget == "" {
		return existing, false
	}
	var kept []string
	removed := false
	for _, part := range strings.Split(existing, ";") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		if normalizePathEntry(trimmed) == normTarget {
			removed = true
			continue
		}
		kept = append(kept, trimmed)
	}
	return strings.Join(kept, ";"), removed
}

func normalizePathEntry(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, `"`)
	p = strings.TrimRight(p, `\/`)
	return strings.ToLower(p)
}

// Install performs a complete MicroCompute installation using store for registry operations.
func Install(ctx context.Context, opts Options, store EnvStore, onProgress func(ProgressEvent)) (InstallResult, error) {
	emit := func(pct int, msg string) {
		if onProgress != nil {
			onProgress(ProgressEvent{Percent: pct, Message: msg})
		}
	}
	if opts.Scope == "" {
		opts.Scope = ScopeUser
	}
	if opts.InstallDir == "" {
		opts.InstallDir = DefaultInstallDir(opts.Scope)
	}
	if opts.Version == "" {
		opts.Version = "0.1.0"
	}
	if len(opts.PayloadBinary) == 0 {
		return InstallResult{}, fmt.Errorf("no microcompute.exe payload available")
	}

	res := InstallResult{
		InstallDir:    filepath.Clean(opts.InstallDir),
		BinaryPath:    filepath.Join(opts.InstallDir, "microcompute.exe"),
		UninstallPath: filepath.Join(opts.InstallDir, "microcompute-uninstall.exe"),
	}

	emit(10, "Creating installation directory...")
	if err := os.MkdirAll(res.InstallDir, 0755); err != nil {
		return res, fmt.Errorf("create install directory %q: %w", res.InstallDir, err)
	}

	emit(28, "Installing microcompute.exe...")
	if err := writeFileAtomic(res.BinaryPath, opts.PayloadBinary, 0755); err != nil {
		return res, fmt.Errorf("write microcompute.exe: %w", err)
	}

	emit(42, "Writing application icon & uninstaller...")
	icoPath := filepath.Join(res.InstallDir, "microcompute.ico")
	_ = writeFileAtomic(icoPath, GenerateAppICO(), 0644)

	if opts.SelfBinaryPath != "" {
		if selfBytes, err := os.ReadFile(opts.SelfBinaryPath); err == nil && len(selfBytes) > 0 {
			_ = writeFileAtomic(res.UninstallPath, selfBytes, 0755)
		}
	}

	if store != nil {
		if opts.AddToPath {
			emit(58, "Updating PATH environment variable...")
			curPath, err := store.GetPath(opts.Scope)
			if err == nil {
				newPath, changed := AppendPathEntry(curPath, res.InstallDir)
				if changed {
					if setErr := store.SetPath(opts.Scope, newPath); setErr != nil {
						return res, fmt.Errorf("update PATH: %w", setErr)
					}
					store.BroadcastEnvChange()
					res.PathUpdated = true
				}
			}
		}

		emit(70, "Registering in Windows Apps & Features...")
		uninstCmd := fmt.Sprintf(`"%s" --uninstall --scope=%s`, res.UninstallPath, opts.Scope)
		if err := store.WriteUninstallEntry(opts.Scope, UninstallMeta{
			DisplayName:     "MicroCompute",
			DisplayVersion:  opts.Version,
			Publisher:       "MicroCompute Contributors",
			URLInfoAbout:    "https://github.com/WillcolsonRx/microcompute",
			DisplayIcon:     icoPath,
			UninstallString: uninstCmd,
			InstallLocation: res.InstallDir,
			EstimatedSizeKB: uint32(len(opts.PayloadBinary)/1024 + 512),
		}); err != nil {
			return res, fmt.Errorf("register uninstaller: %w", err)
		}
	}

	if opts.CreateShortcut {
		emit(80, "Creating Start Menu shortcut...")
		if scPath, err := createStartMenuShortcut(opts.Scope, res.InstallDir, icoPath); err == nil {
			res.ShortcutPath = scPath
		}
	}

	if opts.InstallPSComp {
		emit(86, "Installing PowerShell autocompletion...")
		if compPath, err := installPSCompletion(ctx, res.BinaryPath); err == nil {
			res.CompletionPath = compPath
		}
	}

	if opts.RunInitAutoAdd {
		emit(92, "Scanning ~/.ssh/config and Tailscale devices...")
		initCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		out, _ := exec.CommandContext(initCtx, res.BinaryPath, "init", "--auto-add").CombinedOutput()
		cancel()
		res.InitOutput = strings.TrimSpace(string(out))
	}

	emit(96, "Running quick diagnostics...")
	docTimeout := opts.DoctorTimeout
	if docTimeout <= 0 {
		docTimeout = 8 * time.Second
	}
	docCtx, cancel := context.WithTimeout(ctx, docTimeout)
	docOut, _ := exec.CommandContext(docCtx, res.BinaryPath, "--json", "doctor").Output()
	cancel()
	if len(docOut) > 0 {
		var items []DoctorItem
		if json.Unmarshal(docOut, &items) == nil {
			res.DoctorChecks = items
		}
	}

	emit(100, "Installation complete.")
	return res, nil
}

// Uninstall removes MicroCompute binaries, PATH entry, shortcuts, and registry entry.
func Uninstall(_ context.Context, opts Options, store EnvStore, onProgress func(ProgressEvent)) error {
	emit := func(pct int, msg string) {
		if onProgress != nil {
			onProgress(ProgressEvent{Percent: pct, Message: msg})
		}
	}
	if opts.Scope == "" {
		opts.Scope = ScopeUser
	}
	installDir := opts.InstallDir
	if store != nil {
		if meta, ok, err := store.ReadUninstallEntry(opts.Scope); err == nil && ok && meta.InstallLocation != "" {
			installDir = meta.InstallLocation
		}
	}
	if installDir == "" {
		installDir = DefaultInstallDir(opts.Scope)
	}

	if store != nil {
		emit(25, "Removing MicroCompute from PATH...")
		if curPath, err := store.GetPath(opts.Scope); err == nil {
			if newPath, changed := RemovePathEntry(curPath, installDir); changed {
				if err := store.SetPath(opts.Scope, newPath); err == nil {
					store.BroadcastEnvChange()
				}
			}
		}
		emit(50, "Removing Windows Apps & Features entry...")
		_ = store.DeleteUninstallEntry(opts.Scope)
	}

	emit(70, "Removing Start Menu shortcuts...")
	_ = removeStartMenuShortcut(opts.Scope)

	emit(88, "Removing installed files...")
	_ = os.Remove(filepath.Join(installDir, "microcompute.exe"))
	_ = os.Remove(filepath.Join(installDir, "microcompute.ico"))
	_ = os.Remove(filepath.Join(installDir, "MicroCompute Terminal.bat"))
	_ = os.Remove(filepath.Join(installDir, "microcompute-uninstall.exe"))
	_ = os.Remove(installDir)

	emit(100, "MicroCompute uninstalled.")
	return nil
}

func writeFileAtomic(dest string, data []byte, mode os.FileMode) error {
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	_ = os.Remove(dest)
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func createStartMenuShortcut(scope Scope, installDir, icoPath string) (string, error) {
	programsDir := startMenuProgramsDir(scope)
	if programsDir == "" {
		return "", fmt.Errorf("cannot resolve Start Menu path")
	}
	scDir := filepath.Join(programsDir, "MicroCompute")
	if err := os.MkdirAll(scDir, 0755); err != nil {
		return "", err
	}
	// Create a helper launcher batch file + .url / .lnk via PowerShell WScript.Shell
	batPath := filepath.Join(installDir, "MicroCompute Terminal.bat")
	batBody := fmt.Sprintf("@echo off\r\ntitle MicroCompute\r\nset \"PATH=%s;%%PATH%%\"\r\necho MicroCompute CLI ready. Try: microcompute doctor\r\ncmd /K\r\n", installDir)
	_ = os.WriteFile(batPath, []byte(batBody), 0755)

	lnkPath := filepath.Join(scDir, "MicroCompute Terminal.lnk")
	psScript := fmt.Sprintf(
		`$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut('%s'); $s.TargetPath = '%s'; $s.WorkingDirectory = '%s'; $s.IconLocation = '%s'; $s.Description = 'Launch MicroCompute CLI shell'; $s.Save()`,
		escapePS(lnkPath), escapePS(batPath), escapePS(installDir), escapePS(icoPath),
	)
	if out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", psScript).CombinedOutput(); err != nil {
		return "", fmt.Errorf("create shortcut: %w (%s)", err, string(out))
	}
	return lnkPath, nil
}

func removeStartMenuShortcut(scope Scope) error {
	programsDir := startMenuProgramsDir(scope)
	if programsDir == "" {
		return nil
	}
	return os.RemoveAll(filepath.Join(programsDir, "MicroCompute"))
}

func startMenuProgramsDir(scope Scope) string {
	if scope == ScopeMachine {
		pd := os.Getenv("ProgramData")
		if pd == "" {
			return ""
		}
		return filepath.Join(pd, "Microsoft", "Windows", "Start Menu", "Programs")
	}
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return ""
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs")
}

func escapePS(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func installPSCompletion(ctx context.Context, binPath string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	compScript, err := exec.CommandContext(ctx, binPath, "completion", "powershell").Output()
	if err != nil {
		return "", err
	}
	mcDir := filepath.Join(home, ".microcompute")
	if err := os.MkdirAll(mcDir, 0700); err != nil {
		return "", err
	}
	compFile := filepath.Join(mcDir, "completion.ps1")
	if err := os.WriteFile(compFile, compScript, 0600); err != nil {
		return "", err
	}

	// Ensure Windows PowerShell profile sources completion.ps1 once
	profDir := filepath.Join(home, "Documents", "WindowsPowerShell")
	_ = os.MkdirAll(profDir, 0755)
	profPath := filepath.Join(profDir, "Microsoft.PowerShell_profile.ps1")
	sourceLine := fmt.Sprintf(`. "%s"`, compFile)
	existing, _ := os.ReadFile(profPath)
	if !strings.Contains(string(existing), compFile) {
		var buf bytes.Buffer
		buf.Write(existing)
		if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
			buf.WriteString("\r\n")
		}
		buf.WriteString("# MicroCompute shell completion\r\n" + sourceLine + "\r\n")
		_ = os.WriteFile(profPath, buf.Bytes(), 0644)
	}
	return compFile, nil
}

// GenerateAppICO builds a crisp 32x32 32-bit RGBA Windows .ico icon in pure Go
// (dark slate badge with emerald-to-cyan compute nodes) with zero external assets.
func GenerateAppICO() []byte {
	const w, h = 32, 32
	pixels := make([]byte, w*h*4) // BGRA bottom-up for ICO BMP DIB
	setPx := func(x, y int, r, g, b, a uint8) {
		if x < 0 || x >= w || y < 0 || y >= h {
			return
		}
		row := (h - 1 - y) * w * 4
		idx := row + x*4
		pixels[idx+0] = b
		pixels[idx+1] = g
		pixels[idx+2] = r
		pixels[idx+3] = a
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// Rounded rect SDF-ish mask (radius 6)
			dx, dy := 0, 0
			if x < 6 {
				dx = 6 - x
			} else if x >= w-6 {
				dx = x - (w - 7)
			}
			if y < 6 {
				dy = 6 - y
			} else if y >= h-6 {
				dy = y - (h - 7)
			}
			if dx*dx+dy*dy > 36 {
				continue
			}
			// Dark navy gradient background
			r := uint8(11 + y/3)
			g := uint8(18 + y/2)
			b := uint8(34 + y/2)
			setPx(x, y, r, g, b, 255)
		}
	}

	// Draw stylized M/nodes emblem in cyan/emerald
	drawDot := func(cx, cy, rad int, r, g, b uint8) {
		for y := cy - rad; y <= cy+rad; y++ {
			for x := cx - rad; x <= cx+rad; x++ {
				if (x-cx)*(x-cx)+(y-cy)*(y-cy) <= rad*rad {
					setPx(x, y, r, g, b, 255)
				}
			}
		}
	}
	// Connecting lines between 3 compute nodes
	for t := 0; t <= 16; t++ {
		setPx(8+t/2, 20-t/2, 56, 189, 248, 255)
		setPx(16+t/2, 12+t/2, 52, 211, 153, 255)
		setPx(8+t, 20, 56, 189, 248, 255)
	}
	drawDot(8, 20, 3, 56, 189, 248)
	drawDot(16, 11, 3, 52, 211, 153)
	drawDot(24, 20, 3, 56, 189, 248)

	// Build ICONDIR + ICONDIRENTRY + BITMAPINFOHEADER + pixels + AND mask (128 bytes)
	andMask := make([]byte, (w/8)*h)
	dibSize := 40 + len(pixels) + len(andMask)

	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&out, binary.LittleEndian, uint16(1)) // type = ICO
	_ = binary.Write(&out, binary.LittleEndian, uint16(1)) // count = 1

	// ICONDIRENTRY (16 bytes)
	out.WriteByte(byte(w))
	out.WriteByte(byte(h))
	out.WriteByte(0)
	out.WriteByte(0)
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(32))
	_ = binary.Write(&out, binary.LittleEndian, uint32(dibSize))
	_ = binary.Write(&out, binary.LittleEndian, uint32(6+16))

	// BITMAPINFOHEADER (40 bytes)
	_ = binary.Write(&out, binary.LittleEndian, uint32(40))
	_ = binary.Write(&out, binary.LittleEndian, int32(w))
	_ = binary.Write(&out, binary.LittleEndian, int32(h*2)) // XOR + AND masks
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(32))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(pixels)+len(andMask)))
	_ = binary.Write(&out, binary.LittleEndian, int32(0))
	_ = binary.Write(&out, binary.LittleEndian, int32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))

	out.Write(pixels)
	out.Write(andMask)
	return out.Bytes()
}
