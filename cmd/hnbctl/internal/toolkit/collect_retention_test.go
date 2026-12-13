package toolkit

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

var retentionNow = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)

func collectorWithRetention(until time.Time) *DiagnosticCollector {
	c := &DiagnosticCollector{BundleID: "bundle-retention", CollectedAt: retentionNow, RetainUntil: until}
	_ = c.AddJSON("tool/identity.json", map[string]any{"toolVersion": "test"})
	return c
}

// 未设置保留期时必须有默认值，且默认窗口在允许范围内。
func TestBundleDefaultsToThirtyDayRetention(t *testing.T) {
	c := collectorWithRetention(time.Time{})
	identity := c.Identity()
	if got := identity.RetainUntil.Sub(identity.CollectedAt); got != DefaultBundleRetention {
		t.Fatalf("default retention is %s, want %s", got, DefaultBundleRetention)
	}
	var raw bytes.Buffer
	if err := c.WriteArchive(&raw); err != nil {
		t.Fatalf("default retention must be writable: %v", err)
	}
}

// 已经过期的保留窗口不得被写成归档：产出即负债。
func TestBundleRefusesElapsedRetentionWindow(t *testing.T) {
	for name, until := range map[string]time.Time{
		"equal to collection time": retentionNow,
		"before collection time":   retentionNow.Add(-time.Hour),
	} {
		t.Run(name, func(t *testing.T) {
			var raw bytes.Buffer
			err := collectorWithRetention(until).WriteArchive(&raw)
			if err == nil {
				t.Fatal("expired retention window was accepted")
			}
			if !strings.Contains(err.Error(), "already elapsed") {
				t.Fatalf("unexpected error: %v", err)
			}
			if raw.Len() != 0 {
				t.Fatal("archive bytes were written despite an expired window")
			}
		})
	}
}

// 上限是 90 天：恰好 90 天可写，多一秒即拒。
func TestBundleRetentionUpperBoundIsEnforced(t *testing.T) {
	var atLimit bytes.Buffer
	if err := collectorWithRetention(retentionNow.Add(MaxBundleRetention)).WriteArchive(&atLimit); err != nil {
		t.Fatalf("exactly %s must be accepted: %v", MaxBundleRetention, err)
	}
	var over bytes.Buffer
	err := collectorWithRetention(retentionNow.Add(MaxBundleRetention + time.Second)).WriteArchive(&over)
	if err == nil {
		t.Fatal("retention beyond the maximum was accepted")
	}
	if !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("unexpected error: %v", err)
	}
	if over.Len() != 0 {
		t.Fatal("archive bytes were written despite an over-long retention")
	}
}

// 文件写出路径同样受约束，不能靠换写入方式绕过。
func TestBundleFileWriteHonoursRetentionBound(t *testing.T) {
	target := t.TempDir() + "/diagnostics.tar.gz"
	if err := collectorWithRetention(retentionNow.Add(-time.Minute)).WriteArchiveFile(target); err == nil {
		t.Fatal("expired retention window was written to a file")
	}
}
