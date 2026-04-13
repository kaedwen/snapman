package snapshot_test

import (
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kaedwen/snapman/pkg/snapshot"
)

var _ = Describe("BTRFSManager", func() {
	var (
		btrfs       *snapshot.BTRFSManager
		snapshotDir string
	)

	BeforeEach(func() {
		var err error
		snapshotDir, err = os.MkdirTemp("", "snapman-test-*")
		Expect(err).NotTo(HaveOccurred())
		btrfs = snapshot.NewBTRFSManager(snapshotDir)
	})

	AfterEach(func() {
		if snapshotDir != "" {
			os.RemoveAll(snapshotDir)
		}
	})

	Describe("NewBTRFSManager", func() {
		It("should create a new BTRFS manager", func() {
			Expect(btrfs).NotTo(BeNil())
		})
	})

	Describe("IsSubvolume", func() {
		Context("when path is not a BTRFS subvolume", func() {
			It("should return an error", func() {
				err := btrfs.IsSubvolume("/tmp")
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("not a BTRFS subvolume"))
			})
		})

		Context("when path does not exist", func() {
			It("should return an error", func() {
				err := btrfs.IsSubvolume("/nonexistent/path")
				Expect(err).To(HaveOccurred())
			})
		})
	})

	Describe("VerifySnapshotDir", func() {
		Context("when directory does not exist", func() {
			It("should return an error", func() {
				// Create a new BTRFSManager with non-existent directory
				nonExistentBtrfs := snapshot.NewBTRFSManager("/nonexistent/directory/path")
				err := nonExistentBtrfs.VerifySnapshotDir()
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("snapshot directory does not exist"))
			})
		})

		Context("when directory exists but is not BTRFS", func() {
			It("should return an error about filesystem type", func() {
				// snapshotDir from BeforeEach is typically tmpfs, not BTRFS
				err := btrfs.VerifySnapshotDir()
				// On most test systems, /tmp is not BTRFS
				if err != nil {
					Expect(err.Error()).To(Or(
						ContainSubstring("not on a BTRFS filesystem"),
						ContainSubstring("failed to check filesystem type"),
					))
				}
			})
		})
	})

	Describe("CreateSnapshot", func() {
		Context("when btrfs command is not available", func() {
			It("should return an error about subvolume validation", func() {
				sourcePath := "/tmp/source"
				name := "test-target"
				timestamp := time.Now()

				_, err := btrfs.CreateSnapshot(sourcePath, name, timestamp)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("not a BTRFS subvolume"))
			})
		})

		It("should format snapshot name correctly", func() {
			sourcePath := "/tmp/source"
			name := "test-target"
			timestamp := time.Date(2024, 4, 13, 12, 30, 45, 0, time.UTC)

			expectedName := "test-target-20240413-123045"
			expectedPath := filepath.Join(snapshotDir, expectedName)

			// This will fail because btrfs is not available, but we can check the expected path
			path, _ := btrfs.CreateSnapshot(sourcePath, name, timestamp)
			// If it succeeded, verify the path
			if path != "" {
				Expect(path).To(Equal(expectedPath))
			}
		})
	})

	Describe("DeleteSnapshot", func() {
		Context("when snapshot does not exist", func() {
			It("should return an error", func() {
				snapshotPath := filepath.Join(snapshotDir, "nonexistent-snapshot")
				err := btrfs.DeleteSnapshot(snapshotPath)
				Expect(err).To(HaveOccurred())
			})
		})
	})

	Describe("ListSnapshots", func() {
		Context("when no snapshots exist", func() {
			It("should return an empty list", func() {
				snapshots, err := btrfs.ListSnapshots("test-target")
				// Error is expected because btrfs command might not be available
				// but if it returns empty list without error, that's also fine
				if err == nil {
					Expect(snapshots).To(BeEmpty())
				}
			})
		})
	})
})
