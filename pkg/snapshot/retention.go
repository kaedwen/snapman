package snapshot

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kaedwen/snapman/pkg/config"
)

// RetentionManager handles snapshot retention and cleanup
type RetentionManager struct {
	snapshotDir string
	btrfs       *BTRFSManager
}

// NewRetentionManager creates a new retention manager
func NewRetentionManager(snapshotDir string) *RetentionManager {
	return &RetentionManager{
		snapshotDir: snapshotDir,
		btrfs:       NewBTRFSManager(snapshotDir),
	}
}

type retentionSnapshot struct {
	path      string
	timestamp time.Time
	isMonthly bool
}

// ApplyRetention applies the retention policy for a target
func (r *RetentionManager) ApplyRetention(target config.SnapshotTarget) error {
	// List all snapshots for this target
	pattern := filepath.Join(r.snapshotDir, target.Name+"-*")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("failed to glob snapshots: %w", err)
	}

	snapshots := make([]retentionSnapshot, 0)
	for _, match := range matches {
		base := filepath.Base(match)

		// Skip monthly symlinks
		if strings.Contains(base, "-monthly-") {
			continue
		}

		// Extract timestamp from name (format: target-20060102-150405)
		parts := strings.Split(base, "-")
		if len(parts) < 3 {
			continue
		}

		timestampStr := parts[len(parts)-2] + parts[len(parts)-1]
		ts, err := time.Parse("20060102150405", timestampStr)
		if err != nil {
			log.Printf("Warning: could not parse timestamp from %s: %v", base, err)
			continue
		}

		// Check if this snapshot is referenced by a monthly link
		isMonthly := r.isMonthlySnapshot(target.Name, match)

		snapshots = append(snapshots, retentionSnapshot{
			path:      match,
			timestamp: ts,
			isMonthly: isMonthly,
		})
	}

	// Sort by timestamp (newest first)
	sort.Slice(snapshots, func(i, j int) bool {
		return snapshots[i].timestamp.After(snapshots[j].timestamp)
	})

	// Create monthly link for first snapshot of the month if needed
	if err := r.ensureMonthlySnapshot(target.Name, snapshots); err != nil {
		log.Printf("Warning: failed to create monthly snapshot link: %v", err)
	}

	// Remove old daily snapshots (keep last N, but preserve monthly)
	dailyCount := 0
	for _, snap := range snapshots {
		if snap.isMonthly {
			continue // Never delete monthly snapshots here
		}

		dailyCount++
		if dailyCount > target.Retention.Daily {
			log.Printf("Removing old daily snapshot: %s", snap.path)
			if err := r.btrfs.DeleteSnapshot(snap.path); err != nil {
				log.Printf("Warning: failed to delete snapshot %s: %v", snap.path, err)
			}
		}
	}

	// Remove old monthly snapshots
	if err := r.cleanupMonthlySnapshots(target); err != nil {
		log.Printf("Warning: failed to cleanup monthly snapshots: %v", err)
	}

	return nil
}

// isMonthlySnapshot checks if a snapshot is referenced by a monthly link
func (r *RetentionManager) isMonthlySnapshot(targetName, snapshotPath string) bool {
	pattern := filepath.Join(r.snapshotDir, targetName+"-monthly-*")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return false
	}

	for _, match := range matches {
		link, err := os.Readlink(match)
		if err != nil {
			continue
		}

		// Resolve relative link
		linkPath := link
		if !filepath.IsAbs(link) {
			linkPath = filepath.Join(r.snapshotDir, link)
		}

		if linkPath == snapshotPath || filepath.Base(linkPath) == filepath.Base(snapshotPath) {
			return true
		}
	}

	return false
}

// ensureMonthlySnapshot creates a monthly link for the first snapshot of the month
func (r *RetentionManager) ensureMonthlySnapshot(targetName string, snapshots []retentionSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}

	// Get current month
	currentMonth := time.Now().Format("200601")
	monthlyLink := filepath.Join(r.snapshotDir, fmt.Sprintf("%s-monthly-%s", targetName, currentMonth))

	// Check if monthly link already exists
	if _, err := os.Lstat(monthlyLink); err == nil {
		return nil // Already exists
	}

	// Find the newest snapshot from this month
	for _, snap := range snapshots {
		if snap.timestamp.Format("200601") == currentMonth {
			// Create symlink
			target := filepath.Base(snap.path)
			if err := os.Symlink(target, monthlyLink); err != nil {
				return fmt.Errorf("failed to create monthly link: %w", err)
			}
			log.Printf("Created monthly snapshot link: %s -> %s", monthlyLink, target)
			return nil
		}
	}

	return nil
}

// cleanupMonthlySnapshots removes old monthly snapshots
func (r *RetentionManager) cleanupMonthlySnapshots(target config.SnapshotTarget) error {
	pattern := filepath.Join(r.snapshotDir, target.Name+"-monthly-*")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("failed to glob monthly snapshots: %w", err)
	}

	type monthlySnap struct {
		linkPath   string
		targetPath string
		month      string
	}

	monthlies := make([]monthlySnap, 0)
	for _, match := range matches {
		target, err := os.Readlink(match)
		if err != nil {
			continue
		}

		targetPath := target
		if !filepath.IsAbs(target) {
			targetPath = filepath.Join(r.snapshotDir, target)
		}

		// Extract month from link name
		base := filepath.Base(match)
		parts := strings.Split(base, "-monthly-")
		if len(parts) != 2 {
			continue
		}

		monthlies = append(monthlies, monthlySnap{
			linkPath:   match,
			targetPath: targetPath,
			month:      parts[1],
		})
	}

	// Sort by month (newest first)
	sort.Slice(monthlies, func(i, j int) bool {
		return monthlies[i].month > monthlies[j].month
	})

	// Remove old monthly snapshots
	for i, monthly := range monthlies {
		if i >= target.Retention.Monthly {
			log.Printf("Removing old monthly snapshot: %s", monthly.linkPath)

			// Remove symlink
			if err := os.Remove(monthly.linkPath); err != nil {
				log.Printf("Warning: failed to remove monthly link %s: %v", monthly.linkPath, err)
			}

			// Remove snapshot
			if err := r.btrfs.DeleteSnapshot(monthly.targetPath); err != nil {
				log.Printf("Warning: failed to delete monthly snapshot %s: %v", monthly.targetPath, err)
			}
		}
	}

	return nil
}
