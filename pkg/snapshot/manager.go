package snapshot

import (
	"fmt"
	"log"
	"time"

	"github.com/kaedwen/snapman/pkg/config"
	"github.com/kaedwen/snapman/pkg/executor"
)

// Manager orchestrates the snapshot lifecycle
type Manager struct {
	config   *config.Config
	executor *executor.Executor
}

// NewManager creates a new snapshot manager
func NewManager(cfg *config.Config) *Manager {
	return &Manager{
		config:   cfg,
		executor: executor.NewExecutor(),
	}
}

// CreateSnapshots creates snapshots for all configured targets
func (m *Manager) CreateSnapshots() error {
	timestamp := time.Now()
	var errors []error

	for _, target := range m.config.Targets {
		targetStart := time.Now()
		log.Printf("Processing target: %s", target.Name)

		// Set default timeout if not specified
		timeout := target.Timeout
		if timeout == 0 {
			timeout = 30 * time.Second
		}

		// Process target with timeout
		done := make(chan error, 1)
		go func() {
			done <- m.processTarget(target, timestamp)
		}()

		select {
		case err := <-done:
			elapsed := time.Since(targetStart)
			if err != nil {
				log.Printf("ERROR: %v (took %.2fs)", err, elapsed.Seconds())
				errors = append(errors, err)
			} else {
				log.Printf("Target %s completed successfully (took %.2fs)", target.Name, elapsed.Seconds())
			}
		case <-time.After(timeout):
			elapsed := time.Since(targetStart)
			// Cleanup async processes on timeout
			m.executor.Cleanup()
			errMsg := fmt.Errorf("target %s timed out after %.2fs (limit: %.0fs)", target.Name, elapsed.Seconds(), timeout.Seconds())
			log.Printf("ERROR: %v", errMsg)
			errors = append(errors, errMsg)
		}
	}

	// Return combined error if any targets failed
	if len(errors) > 0 {
		return fmt.Errorf("snapshot creation failed for %d target(s): %v", len(errors), errors)
	}

	return nil
}

// processTarget handles the snapshot creation for a single target
func (m *Manager) processTarget(target config.SnapshotTarget, timestamp time.Time) error {
	// Create BTRFS manager for this target's snapshot directory
	btrfs := NewBTRFSManager(target.SnapshotDir)
	retention := NewRetentionManager(target.SnapshotDir)

	// Verify snapshot directory is valid BTRFS
	if err := btrfs.VerifySnapshotDir(); err != nil {
		return fmt.Errorf("snapshot directory validation failed for %s: %w", target.Name, err)
	}

	// Verify target path is a BTRFS subvolume
	log.Printf("Verifying %s is a BTRFS subvolume...", target.Path)
	if err := btrfs.IsSubvolume(target.Path); err != nil {
		return fmt.Errorf("target validation failed for %s: %w", target.Name, err)
	}

	// Execute pre-exec commands
	if len(target.PreExec) > 0 {
		log.Printf("Executing pre-exec commands for %s", target.Name)
		if err := m.executor.Execute(target.PreExec); err != nil {
			m.executor.Cleanup()
			return fmt.Errorf("pre-exec failed for %s: %w", target.Name, err)
		}
	}

	// Create snapshot
	log.Printf("Creating snapshot for %s", target.Name)
	snapshotPath, err := btrfs.CreateSnapshot(target.Path, target.Name, timestamp)
	if err != nil {
		m.executor.Cleanup()
		return fmt.Errorf("snapshot creation failed for %s: %w", target.Name, err)
	}
	log.Printf("Created snapshot: %s", snapshotPath)

	// Execute post-exec commands (includes killing async processes)
	if len(target.PostExec) > 0 {
		log.Printf("Executing post-exec commands for %s", target.Name)
		if err := m.executor.Execute(target.PostExec); err != nil {
			log.Printf("Warning: post-exec failed for %s: %v", target.Name, err)
		}
	}

	// Cleanup any remaining async processes for this target
	m.executor.Cleanup()

	// Apply retention policy
	if err := retention.ApplyRetention(target); err != nil {
		log.Printf("Warning: retention cleanup failed for %s: %v", target.Name, err)
	}

	return nil
}

// ListSnapshots lists all snapshots for a target
func (m *Manager) ListSnapshots(targetName string) ([]SnapshotInfo, error) {
	// Find the target to get its snapshot directory
	for _, target := range m.config.Targets {
		if target.Name == targetName {
			btrfs := NewBTRFSManager(target.SnapshotDir)
			return btrfs.ListSnapshots(targetName)
		}
	}
	return nil, fmt.Errorf("target not found: %s", targetName)
}

// DeleteSnapshot removes a specific snapshot
func (m *Manager) DeleteSnapshot(snapshotPath string) error {
	// Determine which target's snapshot directory this belongs to
	for _, target := range m.config.Targets {
		btrfs := NewBTRFSManager(target.SnapshotDir)
		return btrfs.DeleteSnapshot(snapshotPath)
	}
	return fmt.Errorf("no targets configured")
}
