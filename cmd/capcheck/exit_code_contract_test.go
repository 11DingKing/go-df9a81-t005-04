package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The exit code is a contract for the batch scheduler that runs capcheck:
// 0 = clean, 1 = capacity gap, 2 = quota or delivery conflict,
// 3 = input missing or format error / no supplier data at all.

const exitHeader = "supplier,quarter,committed_capacity,delivery_lead_days,region,material,material_quota,delivery_window_start,delivery_window_end,vehicle_model\n"

const exitConfigJSON = `{
  "supplier_files": ["suppliers/catl.csv"],
  "demand_forecast": [
    {"quarter": "2026Q1", "vehicle_model": "ModelA", "demand": 10000, "production_start": "2026-01-15"}
  ],
  "material_quota_limits": {"lithium": 5000},
  "delivery_tolerance_days": 7
}`

// Covers demand, stays inside the lithium limit, delivers before the node.
const exitCleanCSV = exitHeader +
	"CATL,2026Q1,10000,30,Anhui,lithium,4000,2025-12-01,2026-01-10,ModelA\n"

// Commits only 6000 against demand 10000.
const exitGapCSV = exitHeader +
	"CATL,2026Q1,6000,30,Anhui,lithium,4000,2025-12-01,2026-01-10,ModelA\n"

// Claims 6000 lithium against the limit of 5000.
const exitQuotaCSV = exitHeader +
	"CATL,2026Q1,10000,30,Anhui,lithium,6000,2025-12-01,2026-01-10,ModelA\n"

// Delivery window ends 2026-02-10, well past production node + 7 days.
const exitLateCSV = exitHeader +
	"CATL,2026Q1,10000,30,Anhui,lithium,4000,2026-01-20,2026-02-10,ModelA\n"

func exitWorkspace(t *testing.T, config string, suppliers map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "suppliers"), 0o755); err != nil {
		t.Fatalf("mkdir suppliers: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(config), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	for name, body := range suppliers {
		if err := os.WriteFile(filepath.Join(dir, "suppliers", name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func exitCodeFor(t *testing.T, dir string) int {
	t.Helper()
	return runCheck([]string{
		"--config", filepath.Join(dir, "config.json"),
		"--out", filepath.Join(dir, "report.json"),
	})
}

func TestCheckExitsZeroWhenAllChecksPass(t *testing.T) {
	dir := exitWorkspace(t, exitConfigJSON, map[string]string{"catl.csv": exitCleanCSV})
	if code := exitCodeFor(t, dir); code != 0 {
		t.Errorf("clean run exit code = %d, want 0", code)
	}
}

func TestCheckExitsOneOnCapacityGap(t *testing.T) {
	dir := exitWorkspace(t, exitConfigJSON, map[string]string{"catl.csv": exitGapCSV})
	if code := exitCodeFor(t, dir); code != 1 {
		t.Errorf("capacity gap exit code = %d, want 1", code)
	}
}

func TestCheckExitsTwoOnQuotaConflict(t *testing.T) {
	dir := exitWorkspace(t, exitConfigJSON, map[string]string{"catl.csv": exitQuotaCSV})
	if code := exitCodeFor(t, dir); code != 2 {
		t.Errorf("quota conflict exit code = %d, want 2", code)
	}
}

func TestCheckExitsTwoOnLateDelivery(t *testing.T) {
	dir := exitWorkspace(t, exitConfigJSON, map[string]string{"catl.csv": exitLateCSV})
	if code := exitCodeFor(t, dir); code != 2 {
		t.Errorf("late delivery exit code = %d, want 2", code)
	}
}

func TestCheckExitsThreeWhenConfigCannotBeLoaded(t *testing.T) {
	dir := t.TempDir()
	code := runCheck([]string{"--config", filepath.Join(dir, "missing.json")})
	if code != 3 {
		t.Errorf("missing config exit code = %d, want 3", code)
	}
}

func TestCheckExitsThreeWhenNoSupplierDataAtAll(t *testing.T) {
	// The only configured supplier file does not exist: nothing to reconcile.
	dir := exitWorkspace(t, exitConfigJSON, nil)
	if code := exitCodeFor(t, dir); code != 3 {
		t.Errorf("no supplier data exit code = %d, want 3", code)
	}
}

func TestCheckKeepsCheckingWhenOnlySomeSupplierFilesAreMissing(t *testing.T) {
	config := `{
  "supplier_files": ["suppliers/catl.csv", "suppliers/gone.csv"],
  "demand_forecast": [
    {"quarter": "2026Q1", "vehicle_model": "ModelA", "demand": 10000, "production_start": "2026-01-15"}
  ],
  "material_quota_limits": {"lithium": 5000},
  "delivery_tolerance_days": 7
}`
	dir := exitWorkspace(t, config, map[string]string{"catl.csv": exitCleanCSV})
	if code := exitCodeFor(t, dir); code != 0 {
		t.Errorf("partially readable input exit code = %d, want 0 (skip and keep going)", code)
	}
}

func TestCheckOnBundledExamplesExitsZero(t *testing.T) {
	out := filepath.Join(t.TempDir(), "report.json")
	code := runCheck([]string{
		"--config", filepath.Join("..", "..", "examples", "config.json"),
		"--out", out,
	})
	if code != 0 {
		t.Errorf("bundled examples exit code = %d, want 0", code)
	}
}
