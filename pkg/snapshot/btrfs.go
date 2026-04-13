package snapshot

import (
	"bufio"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// BTRFSManager handles BTRFS snapshot operations
type BTRFSManager struct {
	snapshotDir string
}

// NewBTRFSManager creates a new BTRFS manager
func NewBTRFSManager(snapshotDir string) *BTRFSManager {
	return &BTRFSManager{
		snapshotDir: snapshotDir,
	}
}

// VerifySnapshotDir checks if the snapshot directory exists and is accessible
func (b *BTRFSManager) VerifySnapshotDir() error {
	// Check if directory exists
	cmd := exec.Command("test", "-d", b.snapshotDir)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("snapshot directory does not exist: %s", b.snapshotDir)
	}

	// Check if it's on a BTRFS filesystem
	cmd = exec.Command("stat", "-f", "-c", "%T", b.snapshotDir)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to check filesystem type: %w", err)
	}

	fsType := strings.TrimSpace(string(output))
	if fsType != "btrfs" {
		return fmt.Errorf("snapshot directory is not on a BTRFS filesystem (found: %s): %s", fsType, b.snapshotDir)
	}

	return nil
}

// CreateSnapshot creates a read-only BTRFS snapshot
func (b *BTRFSManager) CreateSnapshot(sourcePath, name string, timestamp time.Time) (string, error) {
	// Verify source is a BTRFS subvolume
	if err := b.IsSubvolume(sourcePath); err != nil {
		return "", fmt.Errorf("source path is not a BTRFS subvolume: %w", err)
	}

	timestampStr := timestamp.Format("20060102-150405")
	snapshotName := fmt.Sprintf("%s-%s", name, timestampStr)
	snapshotPath := filepath.Join(b.snapshotDir, snapshotName)

	// Create read-only snapshot
	cmd := exec.Command("btrfs", "subvolume", "snapshot", "-r", sourcePath, snapshotPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to create snapshot: %w, output: %s", err, string(output))
	}

	return snapshotPath, nil
}

// IsSubvolume checks if a path is a BTRFS subvolume
func (b *BTRFSManager) IsSubvolume(path string) error {
	cmd := exec.Command("btrfs", "subvolume", "show", path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("not a BTRFS subvolume: %s (output: %s)", path, strings.TrimSpace(string(output)))
	}

	// Additional check: verify output contains subvolume information
	outputStr := string(output)
	if !strings.Contains(outputStr, "Subvolume") && !strings.Contains(outputStr, "Name:") {
		return fmt.Errorf("path exists but is not a valid BTRFS subvolume: %s", path)
	}

	return nil
}

// DeleteSnapshot removes a BTRFS snapshot
func (b *BTRFSManager) DeleteSnapshot(snapshotPath string) error {
	cmd := exec.Command("btrfs", "subvolume", "delete", snapshotPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to delete snapshot: %w, output: %s", err, string(output))
	}
	return nil
}

// ListSnapshots returns all snapshots matching a prefix
func (b *BTRFSManager) ListSnapshots(prefix string) ([]SnapshotInfo, error) {
	cmd := exec.Command("btrfs", "subvolume", "list", "-o", b.snapshotDir)

	// Stream stdout directly without buffering all output in memory
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	// Start the command
	if err := cmd.Start(); err != nil {
		if strings.Contains(err.Error(), "not a subvolume") {
			return []SnapshotInfo{}, nil
		}
		return nil, fmt.Errorf("failed to start btrfs command: %w", err)
	}

	// Stream and parse output line-by-line
	snapshots := make([]SnapshotInfo, 0)
	scanner := bufio.NewScanner(stdout)

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		// Parse: "ID 256 gen 123 top level 5 path .snapshots/mariadb-20240413-120000"
		fields := strings.Fields(line)
		if len(fields) < 9 {
			continue
		}

		// Extract the snapshot name from the path field (last field)
		snapshotName := filepath.Base(fields[8])

		// Filter by prefix
		if !strings.HasPrefix(snapshotName, prefix) {
			continue
		}

		snapshots = append(snapshots, SnapshotInfo{
			Name: snapshotName,
			Path: filepath.Join(b.snapshotDir, snapshotName),
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading btrfs output: %w", err)
	}

	// Wait for command to finish
	if err := cmd.Wait(); err != nil {
		// Empty output is not an error
		if len(snapshots) == 0 {
			return []SnapshotInfo{}, nil
		}
		return nil, fmt.Errorf("btrfs command failed: %w", err)
	}

	return snapshots, nil
}

// SnapshotInfo contains information about a snapshot
type SnapshotInfo struct {
	Name      string
	Path      string
	CreatedAt time.Time
}
