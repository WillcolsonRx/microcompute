package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const (
	// ProjectConfigFileName is the project-level configuration file name.
	ProjectConfigFileName = ".microcompute.yaml"
)

// HomeDir returns MicroCompute's state directory (~/.microcompute by default,
// or MICROCOMPUTE_HOME if set).
func HomeDir() (string, error) {
	if env := os.Getenv("MICROCOMPUTE_HOME"); env != "" {
		return filepath.Clean(env), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	return filepath.Join(home, ".microcompute"), nil
}

// GlobalConfigPath returns the path to the global config file.
func GlobalConfigPath() (string, error) {
	if env := os.Getenv("MICROCOMPUTE_CONFIG"); env != "" {
		return filepath.Clean(env), nil
	}
	dir, err := HomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// LoadGlobal loads global config from path (or default GlobalConfigPath if empty).
// If the file does not exist, returns (DefaultGlobalConfig(), false, nil).
func LoadGlobal(path string) (*GlobalConfig, bool, error) {
	if path == "" {
		var err error
		path, err = GlobalConfigPath()
		if err != nil {
			return nil, false, err
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultGlobalConfig(), false, nil
		}
		return nil, false, fmt.Errorf("read config %s: %w", path, err)
	}

	cfg := DefaultGlobalConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, true, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.Devices == nil {
		cfg.Devices = make(map[string]Device)
	}
	if err := cfg.Validate(); err != nil {
		return nil, true, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, true, nil
}

// SaveGlobal validates and writes cfg with restrictive permissions (0700 dir, 0600 file).
func SaveGlobal(path string, cfg *GlobalConfig) error {
	if path == "" {
		var err error
		path, err = GlobalConfigPath()
		if err != nil {
			return err
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}

	out, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0600); err != nil {
		return fmt.Errorf("write temporary config %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace config %s: %w", path, err)
	}
	return nil
}

// LoadProject loads .microcompute.yaml from workDir if present.
func LoadProject(workDir string) (*ProjectConfig, bool, error) {
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return nil, false, err
		}
	}
	path := filepath.Join(workDir, ProjectConfigFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}
	cfg := &ProjectConfig{Version: CurrentConfigVersion}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, true, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, true, nil
}
