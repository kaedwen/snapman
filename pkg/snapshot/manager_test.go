package snapshot_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kaedwen/snapman/pkg/config"
	"github.com/kaedwen/snapman/pkg/snapshot"
)

var _ = Describe("Manager", func() {
	var (
		manager *snapshot.Manager
		cfg     *config.Config
	)

	BeforeEach(func() {
		cfg = &config.Config{
			SnapshotDir: "/tmp/snapshots-test",
			Targets: []config.SnapshotTarget{
				{
					Name: "test-target",
					Path: "/tmp/test-source",
					Retention: config.RetentionPolicy{
						Daily:   7,
						Monthly: 12,
					},
				},
			},
		}
		manager = snapshot.NewManager(cfg)
	})

	Describe("NewManager", func() {
		It("should create a new manager", func() {
			Expect(manager).NotTo(BeNil())
		})

		It("should initialize with correct config", func() {
			Expect(cfg.SnapshotDir).To(Equal("/tmp/snapshots-test"))
			Expect(cfg.Targets).To(HaveLen(1))
			Expect(cfg.Targets[0].Name).To(Equal("test-target"))
		})
	})

	Describe("CreateSnapshots", func() {
		Context("without btrfs available", func() {
			It("should fail on snapshot directory validation", func() {
				err := manager.CreateSnapshots()
				// Expected to fail because snapshot directory doesn't exist or is not BTRFS
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("snapshot directory"))
			})
		})

		Context("with pre-exec commands", func() {
			BeforeEach(func() {
				cfg.Targets[0].PreExec = []config.ExecCommand{
					{
						Type:    "shell",
						Command: "echo",
						Args:    []string{"test"},
					},
				}
				manager = snapshot.NewManager(cfg)
			})

			It("should have pre-exec commands configured", func() {
				Expect(cfg.Targets[0].PreExec).To(HaveLen(1))
				Expect(cfg.Targets[0].PreExec[0].Type).To(Equal("shell"))
				Expect(cfg.Targets[0].PreExec[0].Command).To(Equal("echo"))
			})
		})

		Context("with post-exec commands", func() {
			BeforeEach(func() {
				cfg.Targets[0].PostExec = []config.ExecCommand{
					{
						Type:    "shell",
						Command: "echo",
						Args:    []string{"cleanup"},
					},
				}
				manager = snapshot.NewManager(cfg)
			})

			It("should have post-exec commands configured", func() {
				Expect(cfg.Targets[0].PostExec).To(HaveLen(1))
				Expect(cfg.Targets[0].PostExec[0].Command).To(Equal("echo"))
			})
		})

		Context("with async commands", func() {
			BeforeEach(func() {
				cfg.Targets[0].PreExec = []config.ExecCommand{
					{
						Type:    "shell",
						Command: "sleep",
						Args:    []string{"1"},
						Async:   true,
					},
				}
				manager = snapshot.NewManager(cfg)
			})

			It("should have async flag set", func() {
				Expect(cfg.Targets[0].PreExec[0].Async).To(BeTrue())
			})
		})
	})

	Describe("Multiple targets", func() {
		BeforeEach(func() {
			cfg.Targets = append(cfg.Targets, config.SnapshotTarget{
				Name: "another-target",
				Path: "/tmp/another-source",
				Retention: config.RetentionPolicy{
					Daily:   14,
					Monthly: 6,
				},
			})
			manager = snapshot.NewManager(cfg)
		})

		It("should manage multiple targets", func() {
			Expect(cfg.Targets).To(HaveLen(2))
			Expect(cfg.Targets[1].Name).To(Equal("another-target"))
			Expect(cfg.Targets[1].Retention.Daily).To(Equal(14))
			Expect(cfg.Targets[1].Retention.Monthly).To(Equal(6))
		})
	})

	Describe("Retention policies", func() {
		Context("with different retention settings", func() {
			BeforeEach(func() {
				cfg.Targets[0].Retention = config.RetentionPolicy{
					Daily:   30,
					Monthly: 24,
				}
			})

			It("should apply custom retention values", func() {
				Expect(cfg.Targets[0].Retention.Daily).To(Equal(30))
				Expect(cfg.Targets[0].Retention.Monthly).To(Equal(24))
			})
		})

		Context("with minimal retention", func() {
			BeforeEach(func() {
				cfg.Targets[0].Retention = config.RetentionPolicy{
					Daily:   1,
					Monthly: 1,
				}
			})

			It("should allow minimal retention", func() {
				Expect(cfg.Targets[0].Retention.Daily).To(Equal(1))
				Expect(cfg.Targets[0].Retention.Monthly).To(Equal(1))
			})
		})
	})

	Describe("Snapshot timestamp formatting", func() {
		It("should format timestamps correctly", func() {
			timestamp := time.Date(2024, 4, 13, 12, 30, 45, 0, time.UTC)
			formatted := timestamp.Format("20060102-150405")
			Expect(formatted).To(Equal("20240413-123045"))
		})

		It("should format monthly timestamps correctly", func() {
			timestamp := time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC)
			formatted := timestamp.Format("200601")
			Expect(formatted).To(Equal("202404"))
		})
	})

	Describe("Error handling with multiple targets", func() {
		BeforeEach(func() {
			// Create config with multiple targets where some will fail
			cfg.Targets = []config.SnapshotTarget{
				{
					Name:        "target1",
					Path:        "/nonexistent/path1",
					SnapshotDir: "/tmp/snapshots1",
					Retention: config.RetentionPolicy{
						Daily:   7,
						Monthly: 12,
					},
				},
				{
					Name:        "target2",
					Path:        "/nonexistent/path2",
					SnapshotDir: "/tmp/snapshots2",
					Retention: config.RetentionPolicy{
						Daily:   7,
						Monthly: 12,
					},
				},
				{
					Name:        "target3",
					Path:        "/nonexistent/path3",
					SnapshotDir: "/tmp/snapshots3",
					Retention: config.RetentionPolicy{
						Daily:   7,
						Monthly: 12,
					},
				},
			}
			manager = snapshot.NewManager(cfg)
		})

		It("should continue processing all targets even when some fail", func() {
			err := manager.CreateSnapshots()
			// Should fail because paths don't exist, but should have tried all targets
			Expect(err).To(HaveOccurred())
			// Error message should mention multiple targets
			Expect(err.Error()).To(ContainSubstring("target(s)"))
		})

		It("should collect errors from all failed targets", func() {
			err := manager.CreateSnapshots()
			Expect(err).To(HaveOccurred())
			// Should report that 3 targets failed (all of them)
			Expect(err.Error()).To(ContainSubstring("3 target(s)"))
		})
	})
})
