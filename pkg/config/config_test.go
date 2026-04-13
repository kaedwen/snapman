package config_test

import (
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kaedwen/snapman/pkg/config"
)

var _ = Describe("Config", func() {
	var tempDir string

	BeforeEach(func() {
		var err error
		tempDir, err = os.MkdirTemp("", "snapman-config-test-*")
		Expect(err).NotTo(HaveOccurred())
	})

	AfterEach(func() {
		if tempDir != "" {
			os.RemoveAll(tempDir)
		}
	})

	Describe("LoadConfig with single file", func() {
		var configFile string

		BeforeEach(func() {
			configFile = filepath.Join(tempDir, "config.yaml")
		})

		Context("with valid single-file configuration", func() {
			BeforeEach(func() {
				content := `snapshot_dir: /var/snapshots
targets:
  - name: test-target
    path: /var/test
    retention:
      daily: 7
      monthly: 12
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should load the configuration successfully", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg).NotTo(BeNil())
				Expect(cfg.SnapshotDir).To(Equal("/var/snapshots"))
				Expect(cfg.Targets).To(HaveLen(1))
			})

			It("should parse target correctly", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())

				target := cfg.Targets[0]
				Expect(target.Name).To(Equal("test-target"))
				Expect(target.Path).To(Equal("/var/test"))
				Expect(target.Retention.Daily).To(Equal(7))
				Expect(target.Retention.Monthly).To(Equal(12))
			})
		})

		Context("with pre-exec and post-exec commands", func() {
			BeforeEach(func() {
				content := `snapshot_dir: /var/snapshots
targets:
  - name: mariadb
    path: /var/mariadb
    pre_exec:
      - type: podman
        command: exec
        args: [mariadb, mysql, "-e", "FLUSH TABLES"]
        env:
          PASSWORD: secret
        async: true
        timeout: 10s
    post_exec:
      - type: shell
        command: echo
        args: ["done"]
    retention:
      daily: 7
      monthly: 12
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should parse pre-exec commands", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())

				target := cfg.Targets[0]
				Expect(target.PreExec).To(HaveLen(1))

				preExec := target.PreExec[0]
				Expect(preExec.Type).To(Equal("podman"))
				Expect(preExec.Command).To(Equal("exec"))
				Expect(preExec.Args).To(Equal([]string{"mariadb", "mysql", "-e", "FLUSH TABLES"}))
				Expect(preExec.Env).To(HaveKeyWithValue("PASSWORD", "secret"))
				Expect(preExec.Async).To(BeTrue())
			})

			It("should parse post-exec commands", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())

				target := cfg.Targets[0]
				Expect(target.PostExec).To(HaveLen(1))

				postExec := target.PostExec[0]
				Expect(postExec.Type).To(Equal("shell"))
				Expect(postExec.Command).To(Equal("echo"))
				Expect(postExec.Args).To(Equal([]string{"done"}))
			})
		})

		Context("with multiple targets", func() {
			BeforeEach(func() {
				content := `snapshot_dir: /var/snapshots
targets:
  - name: target1
    path: /var/target1
    retention:
      daily: 7
      monthly: 12
  - name: target2
    path: /var/target2
    retention:
      daily: 14
      monthly: 6
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should load all targets", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.Targets).To(HaveLen(2))
				Expect(cfg.Targets[0].Name).To(Equal("target1"))
				Expect(cfg.Targets[1].Name).To(Equal("target2"))
			})
		})

		Context("with invalid YAML", func() {
			BeforeEach(func() {
				content := `snapshot_dir: /var/snapshots
invalid yaml: [[[
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should return an error", func() {
				_, err := config.LoadConfig(configFile)
				Expect(err).To(HaveOccurred())
			})
		})

		Context("with missing file", func() {
			It("should return an error", func() {
				_, err := config.LoadConfig("/nonexistent/config.yaml")
				Expect(err).To(HaveOccurred())
			})
		})
	})

	Describe("LoadConfig with split configuration", func() {
		var confDir string

		BeforeEach(func() {
			// Create base config
			baseConfig := `snapshot_dir: /var/snapshots
`
			err := os.WriteFile(filepath.Join(tempDir, "config.yaml"), []byte(baseConfig), 0644)
			Expect(err).NotTo(HaveOccurred())

			// Create conf.d directory
			confDir = filepath.Join(tempDir, "conf.d")
			err = os.Mkdir(confDir, 0755)
			Expect(err).NotTo(HaveOccurred())
		})

		Context("with valid split configuration", func() {
			BeforeEach(func() {
				// Create first target
				target1 := `name: target1
path: /var/target1
retention:
  daily: 7
  monthly: 12
`
				err := os.WriteFile(filepath.Join(confDir, "target1.yaml"), []byte(target1), 0644)
				Expect(err).NotTo(HaveOccurred())

				// Create second target
				target2 := `name: target2
path: /var/target2
retention:
  daily: 14
  monthly: 6
`
				err = os.WriteFile(filepath.Join(confDir, "target2.yaml"), []byte(target2), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should load base config and all targets", func() {
				cfg, err := config.LoadConfig(tempDir)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg).NotTo(BeNil())
				Expect(cfg.SnapshotDir).To(Equal("/var/snapshots"))
				Expect(cfg.Targets).To(HaveLen(2))
			})

			It("should load targets with correct data", func() {
				cfg, err := config.LoadConfig(tempDir)
				Expect(err).NotTo(HaveOccurred())

				// Note: targets may be in any order due to glob
				var target1, target2 config.SnapshotTarget
				for _, t := range cfg.Targets {
					if t.Name == "target1" {
						target1 = t
					} else if t.Name == "target2" {
						target2 = t
					}
				}

				Expect(target1.Name).To(Equal("target1"))
				Expect(target1.Path).To(Equal("/var/target1"))
				Expect(target1.Retention.Daily).To(Equal(7))
				Expect(target1.Retention.Monthly).To(Equal(12))

				Expect(target2.Name).To(Equal("target2"))
				Expect(target2.Path).To(Equal("/var/target2"))
				Expect(target2.Retention.Daily).To(Equal(14))
				Expect(target2.Retention.Monthly).To(Equal(6))
			})
		})

		Context("with .yml extension", func() {
			BeforeEach(func() {
				target := `name: yml-target
path: /var/yml-target
retention:
  daily: 5
  monthly: 3
`
				err := os.WriteFile(filepath.Join(confDir, "target.yml"), []byte(target), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should load .yml files", func() {
				cfg, err := config.LoadConfig(tempDir)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.Targets).To(HaveLen(1))
				Expect(cfg.Targets[0].Name).To(Equal("yml-target"))
			})
		})

		Context("with flat target structure", func() {
			BeforeEach(func() {
				// Create target with flat structure (no 'target:' wrapper)
				target := `name: flat-target
path: /var/flat
pre_exec:
  - type: shell
    command: echo
    args: ["test"]
retention:
  daily: 10
  monthly: 5
`
				err := os.WriteFile(filepath.Join(confDir, "flat.yaml"), []byte(target), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should parse flat structure correctly", func() {
				cfg, err := config.LoadConfig(tempDir)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.Targets).To(HaveLen(1))

				target := cfg.Targets[0]
				Expect(target.Name).To(Equal("flat-target"))
				Expect(target.Path).To(Equal("/var/flat"))
				Expect(target.PreExec).To(HaveLen(1))
				Expect(target.PreExec[0].Command).To(Equal("echo"))
			})
		})

		Context("with no target files", func() {
			It("should load base config with empty targets", func() {
				cfg, err := config.LoadConfig(tempDir)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.SnapshotDir).To(Equal("/var/snapshots"))
				Expect(cfg.Targets).To(BeEmpty())
			})
		})

		Context("with missing base config", func() {
			BeforeEach(func() {
				// Remove base config
				os.Remove(filepath.Join(tempDir, "config.yaml"))
			})

			It("should succeed without config.yaml (now optional)", func() {
				cfg, err := config.LoadConfig(tempDir)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg).NotTo(BeNil())
				// Should have empty global snapshot_dir since no config.yaml
				Expect(cfg.SnapshotDir).To(Equal(""))
			})
		})

		Context("with invalid target file", func() {
			BeforeEach(func() {
				invalid := `name: bad
invalid: [[[
`
				err := os.WriteFile(filepath.Join(confDir, "bad.yaml"), []byte(invalid), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should return an error", func() {
				_, err := config.LoadConfig(tempDir)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("failed to parse target file"))
			})
		})
	})

	Describe("Config structures", func() {
		It("should support all ExecCommand fields", func() {
			cmd := config.ExecCommand{
				Type:      "podman",
				Command:   "exec",
				Args:      []string{"container", "command"},
				Env:       map[string]string{"KEY": "value"},
				Async:     true,
				KillAfter: "5m",
			}

			Expect(cmd.Type).To(Equal("podman"))
			Expect(cmd.Command).To(Equal("exec"))
			Expect(cmd.Args).To(HaveLen(2))
			Expect(cmd.Env).To(HaveKeyWithValue("KEY", "value"))
			Expect(cmd.Async).To(BeTrue())
			Expect(cmd.KillAfter).To(Equal("5m"))
		})

		It("should support RetentionPolicy", func() {
			retention := config.RetentionPolicy{
				Daily:   30,
				Monthly: 24,
			}

			Expect(retention.Daily).To(Equal(30))
			Expect(retention.Monthly).To(Equal(24))
		})

		It("should support SnapshotTarget with timeout", func() {
			target := config.SnapshotTarget{
				Name:    "test",
				Path:    "/var/test",
				Timeout: 60 * time.Second,
				Retention: config.RetentionPolicy{
					Daily:   7,
					Monthly: 12,
				},
			}

			Expect(target.Name).To(Equal("test"))
			Expect(target.Timeout).To(Equal(60 * time.Second))
		})
	})

	Describe("Default snapshot_dir", func() {
		Context("when snapshot_dir is empty", func() {
			var configFile string

			BeforeEach(func() {
				configFile = filepath.Join(tempDir, "config.yaml")
				content := `# No snapshot_dir specified
targets:
  - name: test-target
    path: /var/mnt/storage/test
    retention:
      daily: 7
      monthly: 12
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should default to first target's parent directory + .snapshots", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())
				// Global SnapshotDir stays empty, but target gets default
				Expect(cfg.Targets[0].SnapshotDir).To(Equal("/var/mnt/storage/.snapshots"))
			})
		})

		Context("when snapshot_dir is explicitly set", func() {
			var configFile string

			BeforeEach(func() {
				configFile = filepath.Join(tempDir, "config.yaml")
				content := `snapshot_dir: /custom/snapshots
targets:
  - name: test-target
    path: /var/mnt/storage/test
    retention:
      daily: 7
      monthly: 12
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should use the explicitly set snapshot_dir", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.SnapshotDir).To(Equal("/custom/snapshots"))
			})
		})

		Context("when no targets exist", func() {
			var configFile string

			BeforeEach(func() {
				configFile = filepath.Join(tempDir, "config.yaml")
				content := `# No snapshot_dir and no targets
targets: []
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should have empty snapshot_dir", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.SnapshotDir).To(Equal(""))
			})
		})

		Context("with target-specific snapshot_dir", func() {
			var configFile string

			BeforeEach(func() {
				configFile = filepath.Join(tempDir, "config.yaml")
				content := `snapshot_dir: /global/snapshots
targets:
  - name: target1
    path: /var/mnt/storage/target1
    snapshot_dir: /custom/snapshots/target1
    retention:
      daily: 7
      monthly: 12
  - name: target2
    path: /var/mnt/storage/target2
    retention:
      daily: 7
      monthly: 12
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should use target-specific snapshot_dir when provided", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.Targets[0].SnapshotDir).To(Equal("/custom/snapshots/target1"))
			})

			It("should use global snapshot_dir when target doesn't specify one", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.Targets[1].SnapshotDir).To(Equal("/global/snapshots"))
			})
		})

		Context("with no global snapshot_dir and no target snapshot_dir", func() {
			var configFile string

			BeforeEach(func() {
				configFile = filepath.Join(tempDir, "config.yaml")
				content := `targets:
  - name: test-target
    path: /var/mnt/storage/data
    retention:
      daily: 7
      monthly: 12
`
				err := os.WriteFile(configFile, []byte(content), 0644)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should default to target's parent directory + .snapshots", func() {
				cfg, err := config.LoadConfig(configFile)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.Targets[0].SnapshotDir).To(Equal("/var/mnt/storage/.snapshots"))
			})
		})
	})

	Describe("Split config without config.yaml", func() {
		var confDir string

		BeforeEach(func() {
			// Create conf.d directory WITHOUT config.yaml
			confDir = filepath.Join(tempDir, "conf.d")
			err := os.Mkdir(confDir, 0755)
			Expect(err).NotTo(HaveOccurred())

			// Create target files
			target1 := `name: target1
path: /var/mnt/storage/target1
retention:
  daily: 7
  monthly: 12
`
			err = os.WriteFile(filepath.Join(confDir, "target1.yaml"), []byte(target1), 0644)
			Expect(err).NotTo(HaveOccurred())
		})

		It("should load targets without config.yaml", func() {
			cfg, err := config.LoadConfig(tempDir)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Targets).To(HaveLen(1))
			Expect(cfg.Targets[0].Name).To(Equal("target1"))
		})

		It("should use default snapshot_dir for each target", func() {
			cfg, err := config.LoadConfig(tempDir)
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Targets[0].SnapshotDir).To(Equal("/var/mnt/storage/.snapshots"))
		})
	})
})
