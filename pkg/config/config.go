package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Config represents the main configuration structure
type Config struct {
	SnapshotDir string           `yaml:"snapshot_dir"`
	Targets     []SnapshotTarget `yaml:"targets"`
}

// BaseConfig represents the base configuration with global settings
type BaseConfig struct {
	SnapshotDir string `yaml:"snapshot_dir"`
	// Future: Add global defaults here
}

// TargetConfig represents a single target configuration file
// This is just an alias to SnapshotTarget for clarity
type TargetConfig = SnapshotTarget

// SnapshotTarget defines a single backup target
type SnapshotTarget struct {
	Name        string          `yaml:"name"`
	Path        string          `yaml:"path"`
	SnapshotDir string          `yaml:"snapshot_dir,omitempty"` // Optional: override global snapshot_dir
	PreExec     []ExecCommand   `yaml:"pre_exec,omitempty"`
	PostExec    []ExecCommand   `yaml:"post_exec,omitempty"`
	Retention   RetentionPolicy `yaml:"retention"`
	Timeout     time.Duration   `yaml:"timeout,omitempty"` // Timeout for entire target processing (default: 30s)
}

// ExecCommand represents a command to execute before/after snapshot
type ExecCommand struct {
	Type    string            `yaml:"type"`    // "shell", "podman", "docker"
	Command string            `yaml:"command"` // Command to execute
	Args    []string          `yaml:"args,omitempty"`
	Env     map[string]string `yaml:"env,omitempty"`
	// For async commands (like MariaDB FLUSH with SLEEP)
	Async     bool   `yaml:"async,omitempty"`
	KillAfter string `yaml:"kill_after,omitempty"` // Duration or event name
}

// RetentionPolicy defines how long to keep snapshots
type RetentionPolicy struct {
	Daily   int `yaml:"daily"`   // Keep last N daily snapshots
	Monthly int `yaml:"monthly"` // Keep last N monthly snapshots
}

// LoadConfig reads and parses the YAML configuration file
// Supports multiple formats:
// 1. Directory: path/config.yaml (optional) + path/conf.d/*.yaml
// 2. Single file with targets array: config.yaml with targets: [...]
// 3. Single target file: mariadb.yaml (flat target structure)
func LoadConfig(path string) (*Config, error) {
	// Check if path is a directory or file
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	var cfg *Config
	if info.IsDir() {
		// Load from directory structure: path/config.yaml + path/conf.d/*.yaml
		cfg, err = loadSplitConfig(path)
	} else {
		// Load single file - try to detect format
		cfg, err = loadSingleFile(path)
	}

	if err != nil {
		return nil, err
	}

	// Apply defaults for snapshot_dir
	// Priority: target.SnapshotDir > cfg.SnapshotDir > <parent-dir-of-target>/.snapshots
	for i := range cfg.Targets {
		target := &cfg.Targets[i]

		if target.SnapshotDir == "" {
			// Target doesn't have its own snapshot_dir
			if cfg.SnapshotDir != "" {
				// Use global snapshot_dir
				target.SnapshotDir = cfg.SnapshotDir
			} else {
				// Use target's parent directory + .snapshots
				parentDir := filepath.Dir(target.Path)
				target.SnapshotDir = filepath.Join(parentDir, ".snapshots")
			}
		}
	}

	return cfg, nil
}

// loadSingleFile loads a single YAML file
// Tries to detect if it's a full config or a single target
func loadSingleFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Try to parse as full config first (has targets array)
	var fullCfg Config
	if err := yaml.Unmarshal(data, &fullCfg); err == nil && len(fullCfg.Targets) > 0 {
		// Successfully parsed as full config with targets
		return &fullCfg, nil
	}

	// Try to parse as single target (flat structure)
	var targetCfg TargetConfig
	if err := yaml.Unmarshal(data, &targetCfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Wrap single target in Config
	return &Config{
		SnapshotDir: "", // Will be derived from target
		Targets:     []SnapshotTarget{targetCfg},
	}, nil
}

// loadSingleConfig is kept for backward compatibility
// Deprecated: use loadSingleFile instead
func loadSingleConfig(path string) (*Config, error) {
	return loadSingleFile(path)
}

// loadSplitConfig loads base config and merges target files from conf.d/
func loadSplitConfig(baseDir string) (*Config, error) {
	// Initialize result config with empty settings
	cfg := &Config{
		SnapshotDir: "",
		Targets:     []SnapshotTarget{},
	}

	// Load base configuration if it exists (optional)
	baseFile := filepath.Join(baseDir, "config.yaml")
	baseData, err := os.ReadFile(baseFile)
	if err == nil {
		// config.yaml exists, parse it
		var base BaseConfig
		if err := yaml.Unmarshal(baseData, &base); err != nil {
			return nil, fmt.Errorf("failed to parse base config: %w", err)
		}
		cfg.SnapshotDir = base.SnapshotDir
	} else if !os.IsNotExist(err) {
		// Real error (not just missing file)
		return nil, fmt.Errorf("failed to read base config %s: %w", baseFile, err)
	}
	// If file doesn't exist, that's okay - continue with empty SnapshotDir

	// Load target files from conf.d/
	confDir := filepath.Join(baseDir, "conf.d")
	targetFiles, err := filepath.Glob(filepath.Join(confDir, "*.yaml"))
	if err != nil {
		return nil, fmt.Errorf("failed to glob target files: %w", err)
	}

	// Also check for .yml extension
	ymlFiles, err := filepath.Glob(filepath.Join(confDir, "*.yml"))
	if err != nil {
		return nil, fmt.Errorf("failed to glob target files: %w", err)
	}
	targetFiles = append(targetFiles, ymlFiles...)

	// Load each target file
	for _, targetFile := range targetFiles {
		targetData, err := os.ReadFile(targetFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read target file %s: %w", targetFile, err)
		}

		var targetCfg TargetConfig
		if err := yaml.Unmarshal(targetData, &targetCfg); err != nil {
			return nil, fmt.Errorf("failed to parse target file %s: %w", targetFile, err)
		}

		cfg.Targets = append(cfg.Targets, targetCfg)
	}

	return cfg, nil
}
