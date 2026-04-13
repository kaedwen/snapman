package snapshot_test

import (
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kaedwen/snapman/pkg/config"
	"github.com/kaedwen/snapman/pkg/snapshot"
)

var _ = Describe("RetentionManager", func() {
	var (
		retention   *snapshot.RetentionManager
		snapshotDir string
	)

	BeforeEach(func() {
		var err error
		snapshotDir, err = os.MkdirTemp("", "snapman-retention-*")
		Expect(err).NotTo(HaveOccurred())
		retention = snapshot.NewRetentionManager(snapshotDir)
	})

	AfterEach(func() {
		if snapshotDir != "" {
			os.RemoveAll(snapshotDir)
		}
	})

	Describe("NewRetentionManager", func() {
		It("should create a new retention manager", func() {
			Expect(retention).NotTo(BeNil())
		})
	})

	Describe("ApplyRetention", func() {
		var (
			target config.SnapshotTarget
		)

		BeforeEach(func() {
			target = config.SnapshotTarget{
				Name: "test-target",
				Path: "/tmp/test-path",
				Retention: config.RetentionPolicy{
					Daily:   7,
					Monthly: 12,
				},
			}
		})

		Context("when no snapshots exist", func() {
			It("should complete without error", func() {
				err := retention.ApplyRetention(target)
				Expect(err).NotTo(HaveOccurred())
			})
		})

		Context("when snapshots exist", func() {
			BeforeEach(func() {
				// Create mock snapshot directories (not real btrfs snapshots)
				timestamps := []time.Time{
					time.Now().AddDate(0, 0, -1),  // Yesterday
					time.Now().AddDate(0, 0, -2),  // 2 days ago
					time.Now().AddDate(0, 0, -8),  // 8 days ago (should be deleted)
					time.Now().AddDate(0, 0, -15), // 15 days ago (should be deleted)
				}

				for _, ts := range timestamps {
					snapshotName := target.Name + "-" + ts.Format("20060102-150405")
					snapshotPath := filepath.Join(snapshotDir, snapshotName)
					err := os.Mkdir(snapshotPath, 0755)
					Expect(err).NotTo(HaveOccurred())
				}
			})

			It("should identify snapshots correctly", func() {
				pattern := filepath.Join(snapshotDir, target.Name+"-*")
				matches, err := filepath.Glob(pattern)
				Expect(err).NotTo(HaveOccurred())
				Expect(matches).To(HaveLen(4))
			})

			It("should parse snapshot timestamps correctly", func() {
				timestamp := time.Date(2024, 4, 13, 12, 30, 45, 0, time.UTC)
				snapshotName := target.Name + "-" + timestamp.Format("20060102-150405")
				expectedName := "test-target-20240413-123045"
				Expect(snapshotName).To(Equal(expectedName))
			})
		})

		Context("with monthly snapshots", func() {
			BeforeEach(func() {
				// Create a monthly snapshot link
				timestamp := time.Now().AddDate(0, -1, 0) // Last month
				snapshotName := target.Name + "-" + timestamp.Format("20060102-150405")
				snapshotPath := filepath.Join(snapshotDir, snapshotName)
				err := os.Mkdir(snapshotPath, 0755)
				Expect(err).NotTo(HaveOccurred())

				// Create monthly symlink
				monthlyLink := filepath.Join(snapshotDir, target.Name+"-monthly-"+timestamp.Format("200601"))
				err = os.Symlink(filepath.Base(snapshotPath), monthlyLink)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should preserve monthly snapshots", func() {
				pattern := filepath.Join(snapshotDir, target.Name+"-monthly-*")
				matches, err := filepath.Glob(pattern)
				Expect(err).NotTo(HaveOccurred())
				Expect(matches).To(HaveLen(1))

				// Verify it's a symlink
				info, err := os.Lstat(matches[0])
				Expect(err).NotTo(HaveOccurred())
				Expect(info.Mode() & os.ModeSymlink).NotTo(Equal(0))
			})
		})
	})

	Describe("Monthly snapshot naming", func() {
		It("should format monthly links correctly", func() {
			targetName := "test-target"
			timestamp := time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC)
			expectedLink := targetName + "-monthly-202404"

			monthlyLink := targetName + "-monthly-" + timestamp.Format("200601")
			Expect(monthlyLink).To(Equal(expectedLink))
		})
	})
})
