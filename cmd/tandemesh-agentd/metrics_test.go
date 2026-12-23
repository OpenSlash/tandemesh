package main

import (
	"path/filepath"
	"testing"
)

func TestCollectMetricsMeasuresTheDiskBeforeTheDataDirExists(t *testing.T) {
	metrics := collectMetrics(filepath.Join(t.TempDir(), "not", "yet"))
	if metrics.DiskTotal == 0 {
		t.Fatal("no disk size")
	}
}
