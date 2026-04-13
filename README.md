# snapman - BTRFS Snapshot Manager

A flexible, Go-based snapshot management tool for BTRFS filesystems with support for pre/post execution hooks and retention policies.

## Features

- **Generic pre/post execution hooks** - Run arbitrary commands before/after snapshots
- **Async command support** - For database locking scenarios (MariaDB FLUSH TABLES)
- **Flexible retention policies** - Daily and monthly snapshot retention
- **YAML configuration** - Easy to configure and extend
- **Multiple backup targets** - Snapshot multiple subvolumes with different policies
- **Resilient error handling** - Continues with remaining targets if one fails

## Installation

### Using Make (recommended):
```bash
cd /projects/Private/claude/snapman

# Build optimized release binary
make build-release

# Run tests
make test

# Install to system (uses release build)
make install
```

### Build options:
```bash
make build          # Development build (with debug info, 4.0M)
make build-release  # Optimized release build (-trimpath, -s -w, 2.6M)
make build-all      # Build for multiple architectures (amd64, arm64)
make size           # Compare dev vs release binary sizes
```

The release build uses the following optimizations:
- `-trimpath` - Remove file system paths from the binary
- `-s` - Omit symbol table and debug information  
- `-w` - Omit DWARF symbol table
- Version info embedded via `-ldflags`

### Manual installation:
```bash
cd /projects/Private/claude/snapman
go build -ldflags="-s -w" -trimpath -o snapman ./cmd/snapman
sudo mv snapman /usr/local/bin/

# Create configuration directory structure
sudo mkdir -p /etc/snapman/conf.d

# Copy example configurations
sudo cp config.yaml.base.example /etc/snapman/config.yaml
sudo cp conf.d/mariadb.yaml.example /etc/snapman/conf.d/mariadb.yaml
sudo cp conf.d/seafile.yaml.example /etc/snapman/conf.d/seafile.yaml

# Edit configurations as needed
sudo nano /etc/snapman/config.yaml
sudo nano /etc/snapman/conf.d/mariadb.yaml
```

## Configuration

snapman supports two configuration approaches:

### Option 1: Split Configuration (Recommended)

This approach separates base settings from individual targets, making it easier to manage multiple backup targets.

**Base configuration** at `/etc/snapman/config.yaml` **(OPTIONAL)**:
```yaml
# Optional: Global snapshot directory for all targets
# If not specified, each target uses <parent-dir-of-that-target>/.snapshots
snapshot_dir: /var/mnt/storage/storage-001/.snapshots
```

**Note:** You can omit `config.yaml` entirely! Without it, each target automatically uses its own default: `<parent-dir-of-target>/.snapshots`

**Target files** in `/etc/snapman/conf.d/*.yaml`:

`/etc/snapman/conf.d/mariadb.yaml`:
```yaml
name: mariadb
path: /var/mnt/storage/storage-001/mariadb-storage
# Optional: Timeout for entire target (default: 30s)
timeout: 60s
pre_exec:
  - type: podman
    command: exec
    args: [mariadb, mysql, "-e", "FLUSH TABLES WITH READ LOCK; SELECT SLEEP(3);"]
    env:
      MYSQL_PWD: changeme  # MySQL reads password from this env variable
    async: true
retention:
  daily: 7
  monthly: 12
```

`/etc/snapman/conf.d/seafile.yaml`:
```yaml
name: seafile
path: /var/mnt/storage/storage-001/seafile-storage
retention:
  daily: 7
  monthly: 12
```

`/etc/snapman/conf.d/file-storage.yaml`:
```yaml
name: file-storage
path: /var/mnt/storage/storage-001/file-storage
# Enable recursive snapshots for nested subvolumes
recursive: true
# Optional: Target-specific snapshot directory
# snapshot_dir: /custom/snapshots/file-storage
retention:
  daily: 7
  monthly: 12
```

**Snapshot directory priority:**
1. **Target's `snapshot_dir`** (highest priority) - explicitly set per target
2. **Global `snapshot_dir`** from `config.yaml` - shared default for all targets
3. **Auto-generated** (default) - each target uses `<parent-dir-of-target>/.snapshots`

**Examples:**
- Target path: `/var/mnt/storage/storage-001/mariadb-storage` → auto default: `/var/mnt/storage/storage-001/.snapshots`
- Target path: `/data/seafile` → auto default: `/data/.snapshots`

**Usage with split config**:
```bash
# Pass the directory path containing config.yaml (optional) and conf.d/
snapman -config /etc/snapman

# Or if config.yaml doesn't exist, just having conf.d/ is enough
```

### Option 2: Single File Configuration (Legacy)

Use a single YAML file with all targets (see `config.yaml.example`):

```yaml
# Optional: Global snapshot directory for all targets
# If not specified, each target uses <parent-dir-of-that-target>/.snapshots
snapshot_dir: /var/mnt/storage/storage-001/.snapshots

targets:
  - name: mariadb
    path: /var/mnt/storage/storage-001/mariadb-storage
    # Optional: Target-specific snapshot directory (overrides global)
    # snapshot_dir: /custom/snapshots/mariadb
    pre_exec:
      - type: podman
        command: exec
        args: [mariadb, mysql, "-e", "FLUSH TABLES WITH READ LOCK; SELECT SLEEP(3);"]
        env:
          MYSQL_PWD: changeme
        async: true
    retention:
      daily: 7
      monthly: 12
```

**Usage with single file**:
```bash
snapman -config /etc/snapman/config.yaml
```

### Executor Types

- `shell` - Execute shell commands
- `podman` - Execute podman commands
- `docker` - Execute docker commands

### Nested Subvolumes

**Important:** BTRFS snapshots do NOT include nested subvolumes automatically. If you have nested subvolumes, they will appear as **empty directories** in the snapshot.

**Example:**
```
/storage/file-storage/              (subvolume)
├── documents/                      (regular directory - will be snapshotted)
└── media/user1/                    (nested subvolume - will be EMPTY in snapshot!)
```

**Solution:** Create separate target entries for each subvolume:

```yaml
# Parent subvolume
- name: file-storage
  path: /var/mnt/storage/storage-001/file-storage
  retention:
    daily: 7
    monthly: 12

# Nested subvolume (separate target)
- name: file-storage-user1
  path: /var/mnt/storage/storage-001/file-storage/media/user1
  retention:
    daily: 7
    monthly: 12
```

This approach gives you:
- ✅ **Explicit control** over each subvolume
- ✅ **Different retention policies** per subvolume if needed
- ✅ **Simple and predictable** behavior
- ✅ **No complex recursive logic**

### Async Commands

For scenarios like MariaDB locking:
1. Set `async: true` to start the command in background
2. The snapshot is taken while the command runs
3. Post-exec or cleanup automatically kills the async process

## Usage

```bash
# Show version information
snapman -version

# Create snapshots for all targets
snapman

# Use custom config directory
snapman -config /path/to/config-dir

# Use single config file
snapman -config /path/to/config.yaml

# Use single target file directly
snapman -config /etc/snapman/conf.d/mariadb.yaml

# List snapshots for a target
snapman -list mariadb

# Delete a specific snapshot
snapman -delete /path/to/snapshot
```

## Systemd Timer Setup

Create `/etc/systemd/system/snapman.service`:

```ini
[Unit]
Description=BTRFS Snapshot Manager
After=network.target

[Service]
Type=oneshot
ExecStart=/usr/local/bin/snapman
```

Create `/etc/systemd/system/snapman.timer`:

```ini
[Unit]
Description=Daily BTRFS Snapshots

[Timer]
OnCalendar=daily
Persistent=true

[Install]
WantedBy=timers.target
```

Enable the timer:
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now snapman.timer
```

## Migration from Bash Script

The original `btrfs-snapshot.sh` functionality is fully replicated:
- MariaDB FLUSH TABLES WITH READ LOCK during snapshot
- Daily snapshot retention (7 days)
- Monthly snapshot retention (12 months)
- Automatic cleanup of old snapshots

## Architecture

```
snapman/
├── cmd/snapman/           # CLI application
├── pkg/
│   ├── config/           # YAML configuration parsing
│   ├── executor/         # Generic pre/post command execution
│   └── snapshot/         # BTRFS operations and retention
└── config.yaml.example   # Example configuration
```

## Testing

The project uses [Ginkgo](https://onsi.github.io/ginkgo/) and [Gomega](https://onsi.github.io/gomega/) for BDD-style testing.

### Using Make (recommended):
```bash
# Run all tests
make test

# Run tests with verbose output
make test-verbose

# Run tests with coverage
make test-cover

# Generate HTML coverage report
make test-html
```

### Manual testing:
```bash
# Run all tests
go test ./pkg/...

# Run tests with verbose output
go test -v ./pkg/...

# Run tests for a specific package
go test -v ./pkg/config
go test -v ./pkg/snapshot
```

### Other Make targets:
```bash
make help            # Show all available targets
make build           # Build dev binary (with debug info)
make build-release   # Build optimized release binary
make build-all       # Build for multiple architectures
make size            # Compare binary sizes
make clean           # Remove build artifacts
make fmt             # Format code
make vet             # Run go vet
make tidy            # Tidy go.mod
make all             # Run clean, fmt, vet, test, and build-release
```

### Test coverage:
The test suite covers:
- ✅ Single-file configuration loading
- ✅ Split configuration (base + conf.d/)
- ✅ Flat target structure parsing
- ✅ Pre/post-exec command parsing
- ✅ Async command configuration
- ✅ Retention policy handling
- ✅ Snapshot timestamp formatting
- ✅ Multiple targets management
- ✅ Error handling for invalid configs

**Current coverage**: 86.8% (config), 32.9% (snapshot), 36.5% (overall)
