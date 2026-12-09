# Cross-Platform OS Packages & Distribution Manifests

MicroCompute ships native installers, packages, and ready-to-submit package manager manifests across **Windows**, **macOS**, and **Linux**.

## Summary Matrix

| OS | Package / Format | Architectures | Source / Location |
| --- | --- | --- | --- |
| **Windows** | GUI Setup Wizard (`.exe`) | `amd64`, `arm64` | [GitHub Releases](https://github.com/WillcolsonRx/microcompute/releases/latest) / `cmd/microcompute-setup` |
| **Windows** | Winget Manifest (`.yaml`) | `x64`, `arm64` | [packaging/winget/WillcolsonRx.MicroCompute/](winget/WillcolsonRx.MicroCompute/WillcolsonRx.MicroCompute.yaml) |
| **Windows** | Scoop Manifest (`.json`) | `64bit`, `arm64` | [packaging/scoop/microcompute.json](scoop/microcompute.json) |
| **Windows** | Portable Archive (`.zip`) | `amd64`, `arm64` | [GitHub Releases](https://github.com/WillcolsonRx/microcompute/releases/latest) |
| **Linux (Debian/Ubuntu)** | Native `.deb` package | `amd64`, `arm64` | Built via GoReleaser `nfpms` (`.goreleaser.yaml`) |
| **Linux (Fedora/RHEL)** | Native `.rpm` package | `amd64`, `arm64` | Built via GoReleaser `nfpms` (`.goreleaser.yaml`) |
| **Linux (Alpine)** | Native `.apk` package | `amd64`, `arm64` | Built via GoReleaser `nfpms` (`.goreleaser.yaml`) |
| **Linux (Arch)** | AUR `PKGBUILD` | `x86_64`, `aarch64` | [packaging/aur/microcompute-bin/PKGBUILD](aur/microcompute-bin/PKGBUILD) |
| **macOS & Linux** | Homebrew Formula (`.rb`) | `amd64`, `arm64` | [packaging/homebrew/Formula/microcompute.rb](homebrew/Formula/microcompute.rb) |
| **macOS** | Universal Installer (`.pkg`) | Universal (`amd64` + `arm64`) | Built via [scripts/build-macos-pkg.sh](../scripts/build-macos-pkg.sh) on `macos-latest` |

## Testing & Local Usage Before Registry Submission

### Windows (Winget / Scoop)
```powershell
# Validate the Winget manifest locally with Windows Package Manager CLI
winget validate --manifest packaging\winget\WillcolsonRx.MicroCompute

# Install directly from the local Scoop manifest
scoop install .\packaging\scoop\microcompute.json
```

### macOS & Linux (Homebrew)
```bash
# Install directly from the local formula or tap
brew install --formula ./packaging/homebrew/Formula/microcompute.rb
```

### Linux (`.deb`, `.rpm`, `.apk`, Arch `PKGBUILD`)
On Debian/Ubuntu, Fedora/RHEL, or Alpine once `.deb`/`.rpm`/`.apk` assets are attached to a release (or downloaded from the CI `snapshot-packages` workflow artifact):
```bash
# Debian / Ubuntu
sudo apt install ./microcompute_*.deb

# Fedora / RHEL
sudo dnf install ./microcompute_*.rpm

# Alpine Linux
sudo apk add --allow-untrusted ./microcompute_*.apk

# Arch Linux (from packaging/aur/microcompute-bin/)
makepkg -si
```

## Notes
- Every manifest in `packaging/` uses verified SHA256 hashes matching `v0.1.3` release artifacts.
- External submissions to `microsoft/winget-pkgs`, `ScoopInstaller/Extras`, a Homebrew Tap (`WillcolsonRx/homebrew-tap`), or Arch AUR (`aur.archlinux.org`) should be performed intentionally by the repository owner upon a tagged release (e.g., `v0.1.3` onward, which automatically attaches `.deb`, `.rpm`, `.apk`, and `.pkg` assets via `.github/workflows/release.yml`).
