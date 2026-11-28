package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	reviewed "github.com/larsartmann/vision-review-agent/internal/reviewd"
	bolt "go.etcd.io/bbolt"
)

func TestRunNoArgsPrintsUsageAndExitsUsage(t *testing.T) {
	t.Parallel()

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	if code := run(nil, stdout, stderr); code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}

	if !strings.Contains(stderr.String(), "Usage: visionreviewd") {
		t.Fatalf("stderr missing usage:\n%s", stderr)
	}
}

func TestRunHelpVariants(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"help", "--help", "-h"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

			if code := run([]string{name}, stdout, stderr); code != exitOK {
				t.Fatalf("exit = %d, want %d", code, exitOK)
			}

			if !strings.Contains(stdout.String(), "Commands:") {
				t.Fatalf("stdout missing command list:\n%s", stdout)
			}

			if stderr.Len() != 0 {
				t.Fatalf("help must not write to stderr, got:\n%s", stderr)
			}
		})
	}
}

func TestRunVersion(t *testing.T) {
	t.Parallel()

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	if code := run([]string{"version"}, stdout, stderr); code != exitOK {
		t.Fatalf("exit = %d, want %d", code, exitOK)
	}

	if !strings.HasPrefix(stdout.String(), "visionreviewd ") {
		t.Fatalf("stdout = %q, want version line", stdout.String())
	}
}

func TestRunUnknownCommand(t *testing.T) {
	t.Parallel()

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	if code := run([]string{"explode"}, stdout, stderr); code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}

	if !strings.Contains(stderr.String(), `unknown command "explode"`) {
		t.Fatalf("stderr missing unknown-command error:\n%s", stderr)
	}
}

func TestRunDiscoverPrintsSuggestedConfig(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	shotsDir := filepath.Join(root, "myshop", "screenshots")

	if err := os.MkdirAll(shotsDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(shotsDir, "Home--dark--desktop.png"), []byte("png"), 0o600); err != nil {
		t.Fatalf("write shot: %v", err)
	}

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	if code := run([]string{"discover", root}, stdout, stderr); code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, stderr)
	}

	if !strings.Contains(stdout.String(), `"myshop"`) {
		t.Fatalf("stdout missing discovered project:\n%s", stdout)
	}
}

func TestRunDiscoverRequiresRoot(t *testing.T) {
	t.Parallel()

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	if code := run([]string{"discover"}, stdout, stderr); code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
}

func TestRunOnceMissingConfigFails(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.json")

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"once", "-config", missing}, stdout, stderr)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d", code, exitFailed)
	}

	if !strings.Contains(stderr.String(), missing) {
		t.Fatalf("stderr should mention config path:\n%s", stderr)
	}
}

func TestRunDaemonMissingConfigFails(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.json")

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"run", "-config", missing}, stdout, stderr)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d", code, exitFailed)
	}

	if !strings.Contains(stderr.String(), missing) {
		t.Fatalf("stderr should mention config path:\n%s", stderr)
	}
}

func TestRunCompareRequiresProject(t *testing.T) {
	t.Parallel()

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"compare", "a.png", "b.png"}, stdout, stderr)
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}

	if !strings.Contains(stderr.String(), "-project is required") {
		t.Fatalf("stderr missing project requirement:\n%s", stderr)
	}
}

func TestRunCompareRequiresTwoPaths(t *testing.T) {
	t.Parallel()

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"compare", "-project", "myapp", "a.png"}, stdout, stderr)
	if code != exitUsage {
		t.Fatalf("exit = %d, want %d", code, exitUsage)
	}
}

func TestRunDoctorAllChecksPass(t *testing.T) {
	t.Parallel()

	modelsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/models" {
			http.NotFound(w, req)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"stub"},{"id":"other"}]}`)
	}))
	t.Cleanup(modelsServer.Close)

	dir := t.TempDir()
	shotsDir := filepath.Join(dir, "shots")

	if err := os.MkdirAll(shotsDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(shotsDir, "Home--dark--desktop.png"), []byte("png"), 0o600); err != nil {
		t.Fatalf("write shot: %v", err)
	}

	config := fmt.Sprintf(
		`{"model":"stub","baseUrl":%q,"dataDir":%q,"reviewsDir":%q,"projects":{"myapp":[%q]}}`,
		modelsServer.URL+"/v1",
		filepath.Join(dir, "data"),
		filepath.Join(dir, "reviews"),
		filepath.Join(shotsDir, "*.png"),
	)

	configPath := filepath.Join(dir, "config.json")

	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-config", configPath}, stdout, stderr)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)\n%s", code, exitOK, stderr, stdout)
	}

	out := stdout.String()

	for _, want := range []string{
		"ok   dataDir",
		"ok   reviewsDir",
		"ok   globs myapp: 1 screenshots match",
		"ok   journal: no journal yet",
		"ok   model endpoint: stub listed",
		"0 failed",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout missing %q:\n%s", want, out)
		}
	}
}

func TestRunDoctorFailsOnUnreachableEndpointAndEmptyGlobs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	emptyShots := filepath.Join(dir, "empty")

	if err := os.MkdirAll(emptyShots, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	config := fmt.Sprintf(
		`{"model":"stub","baseUrl":"http://127.0.0.1:1/v1","dataDir":%q,"reviewsDir":%q,"projects":{"myapp":[%q]}}`,
		filepath.Join(dir, "data"),
		filepath.Join(dir, "reviews"),
		filepath.Join(emptyShots, "*.png"),
	)

	configPath := filepath.Join(dir, "config.json")

	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-config", configPath}, stdout, stderr)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d\n%s", code, exitFailed, stdout)
	}

	out := stdout.String()

	if !strings.Contains(out, "FAIL globs myapp: 0 screenshots match") {
		t.Fatalf("stdout should report zero glob matches:\n%s", out)
	}

	if !strings.Contains(out, "FAIL model endpoint") {
		t.Fatalf("stdout should report endpoint failure:\n%s", out)
	}
}

// TestRunDoctorJournalHealthySeeded proves the journal probe actually reads
// and folds a seeded journal instead of only stat-ing the file.
func TestRunDoctorJournalHealthySeeded(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	seedJournal(t, dataDir)

	configPath := doctorTestConfig(t, dataDir)

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-config", configPath}, stdout, stderr)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)\n%s", code, exitOK, stderr, stdout)
	}

	if out := stdout.String(); !strings.Contains(out, "ok   journal: 2 events read and folded") {
		t.Fatalf("stdout missing healthy journal check:\n%s", out)
	}
}

// TestRunDoctorFailsOnCorruptJournal proves a garbage journal file fails
// doctor with a clear message instead of passing silently.
func TestRunDoctorFailsOnCorruptJournal(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	journal := filepath.Join(dataDir, "events.db")

	const notADB = "this is not a bbolt database"

	err := os.WriteFile(journal, []byte(notADB), 0o600)
	if err != nil {
		t.Fatalf("write journal: %v", err)
	}

	configPath := doctorTestConfig(t, dataDir)

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-config", configPath}, stdout, stderr)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d\n%s", code, exitFailed, stdout)
	}

	out := stdout.String()

	if !strings.Contains(out, "FAIL journal") {
		t.Fatalf("stdout should report journal failure:\n%s", out)
	}

	if strings.Contains(out, "locked by another process") {
		t.Fatalf("corrupt journal must not be reported as locked:\n%s", out)
	}
}

// TestRunDoctorLockedJournalSkipsDeepRead proves a journal held by another
// process (a running daemon) does not fail doctor; the deep read is skipped.
func TestRunDoctorLockedJournalSkipsDeepRead(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	seedJournal(t, dataDir)

	journal := filepath.Join(dataDir, "events.db")

	held, err := bolt.Open(
		journal,
		0o600,
		&bolt.Options{Timeout: time.Second},
	)
	if err != nil {
		t.Fatalf("hold journal open: %v", err)
	}

	t.Cleanup(func() {
		if closeErr := held.Close(); closeErr != nil {
			t.Fatalf("close held journal: %v", closeErr)
		}
	})

	configPath := doctorTestConfig(t, dataDir)

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-config", configPath}, stdout, stderr)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)\n%s", code, exitOK, stderr, stdout)
	}

	if out := stdout.String(); !strings.Contains(out, "ok   journal: locked by a running daemon") {
		t.Fatalf("stdout should skip deep read on held journal:\n%s", out)
	}
}

// doctorTestConfig writes a doctor config whose glob matches a screenshot
// and whose model endpoint is a live stub, so only the check under test can
// decide the run's outcome.
func doctorTestConfig(t *testing.T, dataDir string) string {
	t.Helper()

	modelsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"stub"}]}`)
	}))
	t.Cleanup(modelsServer.Close)

	shotsDir := filepath.Join(t.TempDir(), "shots")

	if err := os.MkdirAll(shotsDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(shotsDir, "Home--dark--desktop.png"), []byte("png"), 0o600); err != nil {
		t.Fatalf("write shot: %v", err)
	}

	config := fmt.Sprintf(
		`{"model":"stub","baseUrl":%q,"dataDir":%q,"reviewsDir":%q,"projects":{"myapp":[%q]}}`,
		modelsServer.URL+"/v1",
		dataDir,
		filepath.Join(t.TempDir(), "reviews"),
		filepath.Join(shotsDir, "*.png"),
	)

	configPath := filepath.Join(t.TempDir(), "config.json")

	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return configPath
}

func TestRunDoctorFailsWhenModelNotListed(t *testing.T) {
	t.Parallel()

	modelsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"something-else"}]}`)
	}))
	t.Cleanup(modelsServer.Close)

	dir := t.TempDir()
	shotsDir := filepath.Join(dir, "shots")

	if err := os.MkdirAll(shotsDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(shotsDir, "Home--dark--desktop.png"), []byte("png"), 0o600); err != nil {
		t.Fatalf("write shot: %v", err)
	}

	config := fmt.Sprintf(
		`{"model":"stub","baseUrl":%q,"dataDir":%q,"reviewsDir":%q,"projects":{"myapp":[%q]}}`,
		modelsServer.URL+"/v1",
		filepath.Join(dir, "data"),
		filepath.Join(dir, "reviews"),
		filepath.Join(shotsDir, "*.png"),
	)

	configPath := filepath.Join(dir, "config.json")

	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-config", configPath}, stdout, stderr)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d\n%s", code, exitFailed, stdout)
	}

	if !strings.Contains(stdout.String(), `model "stub" not listed`) {
		t.Fatalf("stdout should report the missing model:\n%s", stdout)
	}
}

func TestRunDoctorMissingConfigFails(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.json")

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-config", missing}, stdout, stderr)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d", code, exitFailed)
	}

	if !strings.Contains(stderr.String(), missing) {
		t.Fatalf("stderr should mention config path:\n%s", stderr)
	}
}

// writeEventConfig writes a minimal valid daemon config pointing data and
// reviews at temp dirs and returns its path.
func writeEventConfig(t *testing.T, dataDir, reviewsDir string) string {
	t.Helper()

	config := fmt.Sprintf(
		"{\"model\": \"stub\", \"baseUrl\": \"http://127.0.0.1:9/v1\", \"dataDir\": %q, \"reviewsDir\": %q, \"projects\": {\"myapp\": [%q]}}",
		dataDir,
		reviewsDir,
		filepath.Join(t.TempDir(), "*.png"),
	)

	path := filepath.Join(t.TempDir(), "config.json")

	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

// seedJournal records one capture and one review event for the myapp Home
// view so events/replay have something to work with.
func seedJournal(t *testing.T, dataDir string) {
	t.Helper()

	store, err := reviewed.OpenStore(filepath.Join(dataDir, "events.db"), slog.Default())
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}

	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Fatalf("close store: %v", closeErr)
		}
	}()

	viewKey, err := reviewed.ParseViewKey("Home--dark--desktop")
	if err != nil {
		t.Fatalf("ParseViewKey: %v", err)
	}

	stamp := time.Date(2026, 8, 16, 20, 0, 0, 0, time.UTC)
	ctx := context.Background()

	if err := store.RecordCapture(ctx, "myapp", viewKey, reviewed.Captured{
		SourcePath: "/shots/Home--dark--desktop.png",
		BlobPath:   "blobs/aa",
		SHA256:     "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		CapturedAt: stamp,
	}); err != nil {
		t.Fatalf("RecordCapture: %v", err)
	}

	if err := store.RecordReview(ctx, "myapp", viewKey, reviewed.Reviewed{
		SHA256:     "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Model:      "stub",
		Markdown:   "fine",
		Score:      7,
		ReviewedAt: stamp.Add(time.Minute),
	}); err != nil {
		t.Fatalf("RecordReview: %v", err)
	}
}

func TestRunEventsPrintsJournal(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	seedJournal(t, dataDir)

	configPath := writeEventConfig(t, dataDir, t.TempDir())

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"events", "-config", configPath}, stdout, stderr)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, stderr)
	}

	out := stdout.String()

	for _, want := range []string{
		"view.captured",
		"view.reviewed",
		"myapp:Home--dark--desktop",
		"score=7/10",
		"2 events",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout missing %q:\n%s", want, out)
		}
	}
}

func TestRunEventsFiltersAndLimits(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()

	seedJournal(t, dataDir)

	configPath := writeEventConfig(t, dataDir, t.TempDir())

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"events", "-config", configPath, "-type", "view.reviewed", "-last", "1"}, stdout, stderr)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, stderr)
	}

	out := stdout.String()

	if strings.Contains(out, "view.captured") {
		t.Fatalf("filtered output must not contain view.captured:\n%s", out)
	}

	if !strings.Contains(out, "1 events") {
		t.Fatalf("stdout should report 1 event:\n%s", out)
	}
}

func TestRunReplayRebuildsReviewsDir(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	reviewsDir := t.TempDir()

	seedJournal(t, dataDir)

	configPath := writeEventConfig(t, dataDir, reviewsDir)

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"replay", "-config", configPath}, stdout, stderr)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, stderr)
	}

	if !strings.Contains(stdout.String(), "1 projects, 1 views, 1 reviews, 0 comparisons") {
		t.Fatalf("stdout missing replay summary:\n%s", stdout)
	}

	review, err := os.ReadFile(filepath.Join(reviewsDir, "myapp", "views", "Home--dark--desktop.md"))
	if err != nil {
		t.Fatalf("read replayed review: %v", err)
	}

	if !strings.Contains(string(review), "7/10") {
		t.Fatalf("replayed review missing score:\n%s", review)
	}

	if _, err := os.Stat(filepath.Join(reviewsDir, "myapp", "INDEX.md")); err != nil {
		t.Fatalf("replay must write INDEX.md: %v", err)
	}
}

// TestRunBackupRestoresAndReplaysEqually drives the backup subcommand
// end-to-end: seed a journal, back it up through the CLI, restore the
// snapshot as a new data dir, and prove Replay rebuilds byte-identical
// markdown from the original and the restored journal.
func TestRunBackupRestoresAndReplaysEqually(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	reviewsOriginal := t.TempDir()

	seedJournal(t, dataDir)

	configPath := writeEventConfig(t, dataDir, reviewsOriginal)

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	if code := run([]string{"replay", "-config", configPath}, stdout, stderr); code != exitOK {
		t.Fatalf("original replay exit = %d (stderr: %s)", code, stderr)
	}

	backupPath := filepath.Join(t.TempDir(), "backup.db")

	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}

	if code := run([]string{"backup", "-config", configPath, backupPath}, stdout, stderr); code != exitOK {
		t.Fatalf("backup exit = %d (stderr: %s)", code, stderr)
	}

	if !strings.Contains(stdout.String(), "backup written:") {
		t.Fatalf("backup stdout missing summary:\n%s", stdout)
	}

	snapshot, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}

	if len(snapshot) == 0 {
		t.Fatal("backup file is empty")
	}

	restoredDataDir := t.TempDir()
	reviewsRestored := t.TempDir()

	restoredJournal := filepath.Join(restoredDataDir, "events.db")

	err = os.WriteFile(restoredJournal, snapshot, 0o600)
	if err != nil {
		t.Fatalf("restore backup into data dir: %v", err)
	}

	restoredConfigPath := writeEventConfig(t, restoredDataDir, reviewsRestored)

	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}

	if code := run([]string{"replay", "-config", restoredConfigPath}, stdout, stderr); code != exitOK {
		t.Fatalf("restored replay exit = %d (stderr: %s)", code, stderr)
	}

	for _, name := range []string{
		filepath.Join("myapp", "views", "Home--dark--desktop.md"),
		filepath.Join("myapp", "INDEX.md"),
	} {
		original, err := os.ReadFile(filepath.Join(reviewsOriginal, name))
		if err != nil {
			t.Fatalf("read original %s: %v", name, err)
		}

		restoredCopy, err := os.ReadFile(filepath.Join(reviewsRestored, name))
		if err != nil {
			t.Fatalf("read restored %s: %v", name, err)
		}

		if !bytes.Equal(original, restoredCopy) {
			t.Fatalf("%s differs after backup/restore roundtrip:\noriginal:\n%s\nrestored:\n%s",
				name, original, restoredCopy)
		}
	}
}

// TestRunDoctorJSONMode proves -json emits a valid, complete report while
// keeping the text-mode default and the exit-code contract.
func TestRunDoctorJSONMode(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	configPath := doctorTestConfig(t, dataDir)

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-json", "-config", configPath}, stdout, stderr)
	if code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)\n%s", code, exitOK, stderr, stdout)
	}

	var report struct {
		Checks []struct {
			Name   string `json:"name"`
			OK     bool   `json:"ok"`
			Detail string `json:"detail"`
		} `json:"checks"`
		Total  int `json:"total"`
		Failed int `json:"failed"`
	}

	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}

	if report.Failed != 0 || report.Total < 5 {
		t.Fatalf("report = %d checks, %d failed, want healthy doctor run", report.Total, report.Failed)
	}

	names := make([]string, 0, len(report.Checks))

	for _, check := range report.Checks {
		names = append(names, check.Name)

		if !check.OK {
			t.Fatalf("check %q unexpectedly failed: %s", check.Name, check.Detail)
		}

		if check.Detail == "" {
			t.Fatalf("check %q has empty detail", check.Name)
		}
	}

	if !slices.Contains(names, "model endpoint") {
		t.Fatalf("report checks %v missing model endpoint", names)
	}
}

// TestRunDoctorEndpointFailureDetail pins the exact failure-detail shape
// doctor reports through the shared probe delegation: the sentinel text,
// the models URL, and the offending reason must all survive into the
// printed line, so a fleet operator can diagnose from doctor output alone.
func TestRunDoctorEndpointFailureDetail(t *testing.T) {
	t.Parallel()

	modelsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"other-model"}]}`)
	}))
	t.Cleanup(modelsServer.Close)

	shotsDir := filepath.Join(t.TempDir(), "shots")

	if err := os.MkdirAll(shotsDir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(shotsDir, "Home--dark--desktop.png"), []byte("png"), 0o600); err != nil {
		t.Fatalf("write screenshot: %v", err)
	}

	dataDir := filepath.Join(t.TempDir(), "data")
	reviewsDir := filepath.Join(t.TempDir(), "reviews")

	config := fmt.Sprintf(`{"model":"stub","baseUrl":"%s/v1","dataDir":%q,"reviewsDir":%q,"projects":{"myapp":[%q]}}`,
		modelsServer.URL, dataDir, reviewsDir, filepath.Join(shotsDir, "*.png"))

	configPath := filepath.Join(t.TempDir(), "config.json")

	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"doctor", "-config", configPath}, stdout, stderr)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d (stderr: %s)\n%s", code, exitFailed, stderr, stdout)
	}

	out := stdout.String()

	for _, want := range []string{
		"FAIL model endpoint: ",
		"model endpoint unhealthy: ",
		`model "stub" not listed at ` + modelsServer.URL + "/v1/models",
		"1 failed",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("doctor output missing %q:\n%s", want, out)
		}
	}
}

func TestRunOnceSkipUnhealthyFlagParses(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.json")

	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}

	code := run([]string{"once", "-skip-unhealthy", "-config", missing}, stdout, stderr)
	if code != exitFailed {
		t.Fatalf("exit = %d, want %d (missing config), stderr:\n%s", code, exitFailed, stderr)
	}

	if strings.Contains(stderr.String(), "flag provided but not defined") {
		t.Fatalf("-skip-unhealthy must parse:\n%s", stderr)
	}
}
