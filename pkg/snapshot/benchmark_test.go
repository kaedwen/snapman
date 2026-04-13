package snapshot_test

import (
	"os"
	"testing"
	"time"

	"github.com/kaedwen/snapman/pkg/snapshot"
)

// BenchmarkListSnapshots benchmarks the ListSnapshots function
func BenchmarkListSnapshots(b *testing.B) {
	snapshotDir, err := os.MkdirTemp("", "snapman-bench-*")
	if err != nil {
		b.Fatal(err)
	}
	defer os.RemoveAll(snapshotDir)

	btrfs := snapshot.NewBTRFSManager(snapshotDir)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = btrfs.ListSnapshots("test")
	}
}

// BenchmarkCreateSnapshot benchmarks snapshot creation
func BenchmarkCreateSnapshot(b *testing.B) {
	snapshotDir, err := os.MkdirTemp("", "snapman-bench-*")
	if err != nil {
		b.Fatal(err)
	}
	defer os.RemoveAll(snapshotDir)

	btrfs := snapshot.NewBTRFSManager(snapshotDir)
	timestamp := time.Now()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = btrfs.CreateSnapshot("/tmp/source", "bench-test", timestamp)
	}
}
