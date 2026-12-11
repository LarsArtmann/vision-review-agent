package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	reviewed "github.com/larsartmann/vision-review-agent/internal/reviewd"
)

// newFlagSet builds a ContinueOnError flag set that writes to the command's
// stderr, so parse failures return errors instead of exiting.
func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	flagSet := flag.NewFlagSet(name, flag.ContinueOnError)
	flagSet.SetOutput(stderr)

	return flagSet
}

// newConfigFlagSet builds a named flag set that already carries the -config
// flag every daemon command shares, so its default and description are
// defined in exactly one place.
func newConfigFlagSet(name string, stderr io.Writer) (*flag.FlagSet, *string) {
	flagSet := newFlagSet(name, stderr)

	return flagSet, flagSet.String("config", reviewed.DefaultConfigPath, "path to the daemon config JSON")
}

// loadDaemonConfig expands and loads the config at path.
func loadDaemonConfig(path string) (reviewed.Config, error) {
	expanded, err := reviewed.ExpandTilde(path)
	if err != nil {
		return reviewed.Config{}, fmt.Errorf("expand config path: %w", err)
	}

	config, err := reviewed.LoadConfig(expanded)
	if err != nil {
		return reviewed.Config{}, fmt.Errorf("load daemon config: %w", err)
	}

	return config, nil
}

// openPipeline builds the full review pipeline from daemon configuration.
func openPipeline(ctx context.Context, config reviewed.Config) (*reviewed.Pipeline, *reviewed.Store, error) {
	reviewer, err := reviewed.NewReviewerFromConfig(ctx, config)
	if err != nil {
		return nil, nil, fmt.Errorf("build reviewer: %w", err)
	}

	store, err := reviewed.OpenStore(reviewed.JournalPath(config.DataDir), slog.Default())
	if err != nil {
		return nil, nil, fmt.Errorf("open event store: %w", err)
	}

	pipeline, err := reviewed.NewPipeline(
		reviewer,
		store,
		reviewed.NewBlobStore(config.DataDir),
		reviewed.NewWriter(config.ReviewsDir),
		slog.Default(),
	)
	if err != nil {
		_ = store.Close()

		return nil, nil, fmt.Errorf("build pipeline: %w", err)
	}

	if len(config.SourceURLs) > 0 {
		pipeline = pipeline.WithSourceURLs(config.SourceURLs)
	}

	return pipeline, store, nil
}

// runOnceCommand runs a single pass over all configured projects.
// -skip-unhealthy gates the pass behind the same endpoint probe the daemon
// loop uses, so cron operators can skip instead of burning doomed model
// calls.
func runOnceCommand(args []string, stdout, stderr io.Writer) int {
	// art-dupl:accept command runners intentionally share the open-and-cleanup prologue; the defer must stay in this frame
	flagSet, configPath := newConfigFlagSet("once", stderr)

	skipUnhealthy := flagSet.Bool("skip-unhealthy", false, "skip the pass when the model endpoint probe fails")

	if err := flagSet.Parse(args); err != nil {
		return exitUsage
	}

	config, err := loadDaemonConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd once: %v\n", err)

		return exitFailed
	}

	pipeline, store, err := openPipeline(context.Background(), config)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd once: %v\n", err)

		return exitFailed
	}

	defer closeStore(store, "once", stderr)

	runner := reviewed.PassRunner(pipeline)

	if *skipUnhealthy {
		gate, gateErr := healthGatedRunner(pipeline, config)
		if gateErr != nil {
			fmt.Fprintf(stderr, "visionreviewd once: %v\n", gateErr)

			return exitFailed
		}

		runner = gate
	}

	result, err := runner.Pass(context.Background(), config.Projects)

	fmt.Fprintf(stdout,
		"pass complete: %d projects, %d views, %d captured, %d skipped, %d reviewed, %d compared\n",
		result.Projects, result.Views, result.Captured, result.Skipped, result.Reviewed, result.Compared)

	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd once: %v\n", err)

		return exitFailed
	}

	return exitOK
}

// runDiscoverCommand walks root and prints a paste-ready config JSON.
func runDiscoverCommand(args []string, stdout, stderr io.Writer) int {
	flagSet := newFlagSet("discover", stderr)

	if err := flagSet.Parse(args); err != nil {
		return exitUsage
	}

	if flagSet.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: visionreviewd discover ROOT")

		return exitUsage
	}

	suggestions, err := reviewed.DiscoverProjects(flagSet.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd discover: %v\n", err)

		return exitFailed
	}

	suggested, err := reviewed.SuggestedConfigJSON(suggestions)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd discover: %v\n", err)

		return exitFailed
	}

	fmt.Fprintln(stdout, suggested)

	return exitOK
}

// runCompareCommand manually compares a BEFORE and AFTER screenshot.
func runCompareCommand(args []string, stdout, stderr io.Writer) int {
	flagSet, configPath := newConfigFlagSet("compare", stderr)

	project := flagSet.String("project", "", "project the compared view belongs to")

	if err := flagSet.Parse(args); err != nil {
		return exitUsage
	}

	if *project == "" {
		fmt.Fprintln(stderr, "visionreviewd compare: -project is required")

		return exitUsage
	}

	if flagSet.NArg() != compareArgCount {
		fmt.Fprintln(stderr, "usage: visionreviewd compare -project NAME BEFORE.png AFTER.png")

		return exitUsage
	}

	before, after := flagSet.Arg(0), flagSet.Arg(1)

	config, err := loadDaemonConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd compare: %v\n", err)

		return exitFailed
	}

	pipeline, store, err := openPipeline(context.Background(), config)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd compare: %v\n", err)

		return exitFailed
	}

	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			fmt.Fprintf(stderr, "visionreviewd compare: close store: %v\n", closeErr)
		}
	}()

	if err := pipeline.CompareManually(context.Background(), *project, before, after); err != nil {
		fmt.Fprintf(stderr, "visionreviewd compare: %v\n", err)

		return exitFailed
	}

	fmt.Fprintf(stdout, "comparison written under %s\n", config.ReviewsDir)

	return exitOK
}

// compareArgCount is the positional argument count compare expects.
const compareArgCount = 2

// healthGatedRunner wraps the pass runner in the endpoint health gate, so the
// daemon loop skips passes while the model endpoint is down instead of
// failing every changed view against it. The config stanza turns the gate
// off and tunes the probe timeout (decision D3: configurable, on by
// default).
func healthGatedRunner(pipeline *reviewed.Pipeline, config reviewed.Config) (reviewed.PassRunner, error) {
	if config.HealthGate != nil && config.HealthGate.Enabled != nil && !*config.HealthGate.Enabled {
		return pipeline, nil
	}

	probeTimeout := reviewed.EndpointProbeTimeout
	if config.HealthGate != nil && config.HealthGate.ProbeTimeout > 0 {
		probeTimeout = config.HealthGate.ProbeTimeout
	}

	gate, err := reviewed.NewHealthGate(pipeline, func(ctx context.Context) error {
		return reviewed.ProbeModelEndpoint(ctx, config, probeTimeout)
	}, slog.Default())
	if err != nil {
		return nil, fmt.Errorf("build health gate: %w", err)
	}

	return gate, nil
}

// runDaemonCommand runs the interval loop until SIGINT/SIGTERM.
// healthGatedRunner wraps the pipeline so a pass whose model endpoint is down is
// skipped with one warning instead of one failed model call per changed
// view; the loop self-heals on the next interval once the endpoint returns.
func runDaemonCommand(args []string, stdout, stderr io.Writer) int {
	// art-dupl:accept command runners intentionally share the open-and-cleanup prologue; the defer must stay in this frame
	opened, code := openConfiguredPipeline("run", args, stderr)
	if opened.failed() {
		return code
	}

	defer closeStore(opened.store, "run", stderr)

	runner, err := healthGatedRunner(opened.pipeline, opened.config)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd run: %v\n", err)

		return exitFailed
	}

	daemon, err := reviewed.NewDaemon(
		runner,
		opened.config.Projects,
		opened.config.Interval,
		slog.Default(),
		reviewed.WithServiceNotifier(reviewed.NewServiceNotifier()),
	)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd run: %v\n", err)

		return exitFailed
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Fprintf(stdout, "visionreviewd: reviewing every %s, Ctrl-C to stop\n", opened.config.Interval)

	if err := daemon.Run(ctx); err != nil {
		fmt.Fprintf(stderr, "visionreviewd run: %v\n", err)

		return exitFailed
	}

	fmt.Fprintln(stdout, "visionreviewd: stopped")

	return exitOK
}

// runEventsCommand prints the recorded event journal with filters.
func runEventsCommand(args []string, stdout, stderr io.Writer) int {
	flagSet, configPath := newConfigFlagSet("events", stderr)

	project := flagSet.String("project", "", "only events of this project")
	view := flagSet.String("view", "", "only events of this view key (e.g. Home--dark--desktop)")
	eventType := flagSet.String("type", "", "only events of this type (view.captured, view.reviewed, view.compared)")
	last := flagSet.Int("last", 0, "print only the last N events (0 prints all)")

	if err := flagSet.Parse(args); err != nil {
		return exitUsage
	}

	config, err := loadDaemonConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd events: %v\n", err)

		return exitFailed
	}

	store, err := reviewed.OpenStore(reviewed.JournalPath(config.DataDir), slog.Default())
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd events: %v\n", err)

		return exitFailed
	}

	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			fmt.Fprintf(stderr, "visionreviewd events: close store: %v\n", closeErr)
		}
	}()

	events, err := store.AllEvents(context.Background())
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd events: %v\n", err)

		return exitFailed
	}

	summaries := filterEventSummaries(reviewed.SummarizeEvents(events), *project, *view, *eventType)
	if *last > 0 && len(summaries) > *last {
		summaries = summaries[len(summaries)-*last:]
	}

	for _, summary := range summaries {
		fmt.Fprintf(stdout, "%s  %-15s  %s:%s  v%d  %s\n",
			summary.OccurredAt.UTC().Format(eventsTimeFormat),
			summary.Type,
			summary.Project,
			summary.ViewKey,
			summary.Version,
			summary.Detail)
	}

	fmt.Fprintf(stdout, "%d events\n", len(summaries))

	return exitOK
}

// eventsTimeFormat stamps event lines in the events command output.
const eventsTimeFormat = "2006-01-02 15:04:05"

// runBackupCommand writes a consistent snapshot of the event journal to the
// output path. bbolt permits exactly one read-write handle and the daemon
// holds it, so run this while the daemon is stopped (e.g. between passes or
// via `systemctl stop`). The snapshot never mutates the source journal.
func runBackupCommand(args []string, stdout, stderr io.Writer) int {
	flagSet, configPath := newConfigFlagSet("backup", stderr)

	wait := flagSet.Duration("wait", reviewed.DefaultBackupLockTimeout,
		"how long to wait for the journal lock before giving up")

	if err := flagSet.Parse(args); err != nil {
		return exitUsage
	}

	if flagSet.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: visionreviewd backup [-config PATH] [-wait DURATION] OUT")

		return exitUsage
	}

	out := flagSet.Arg(0)

	config, err := loadDaemonConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd backup: %v\n", err)

		return exitFailed
	}

	file, err := os.Create(out)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd backup: %v\n", err)

		return exitFailed
	}

	defer file.Close()

	counter := &countingWriter{w: file, n: 0}

	if err := reviewed.BackupJournalFile(reviewed.JournalPath(config.DataDir), counter, *wait); err != nil {
		fmt.Fprintf(stderr, "visionreviewd backup: %v\n", err)

		return exitFailed
	}

	if err := file.Sync(); err != nil {
		fmt.Fprintf(stderr, "visionreviewd backup: fsync: %v\n", err)

		return exitFailed
	}

	fmt.Fprintf(stdout, "backup written: %s (%d bytes)\n", out, counter.n)

	return exitOK
}

// countingWriter counts the bytes written through it so the backup command
// can report the snapshot size.
type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	written, err := c.w.Write(p)
	c.n += int64(written)

	if err != nil {
		return written, fmt.Errorf("write backup bytes: %w", err)
	}

	return written, nil
}

// filterEventSummaries keeps only the summaries matching every non-empty
// filter.
func filterEventSummaries(
	summaries []reviewed.EventSummary,
	project string,
	view string,
	eventType string,
) []reviewed.EventSummary {
	filtered := make([]reviewed.EventSummary, 0, len(summaries))

	for _, summary := range summaries {
		if project != "" && summary.Project != project {
			continue
		}

		if view != "" && summary.ViewKey.String() != view {
			continue
		}

		if eventType != "" && summary.Type != eventType {
			continue
		}

		filtered = append(filtered, summary)
	}

	return filtered
}

// runReplayCommand rebuilds the reviews directory from the event journal.
func runReplayCommand(args []string, stdout, stderr io.Writer) int {
	config, code, ok := parseConfigFlag("replay", args, stderr)
	if !ok {
		return code
	}

	store, err := reviewed.OpenStore(reviewed.JournalPath(config.DataDir), slog.Default())
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd replay: %v\n", err)

		return exitFailed
	}

	defer closeStore(store, "replay", stderr)

	result, err := reviewed.Replay(context.Background(), store, reviewed.NewWriter(config.ReviewsDir))

	fmt.Fprintf(stdout, "replay complete: %d projects, %d views, %d reviews, %d comparisons\n",
		result.Projects, result.Views, result.Reviews, result.Comparisons)

	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd replay: %v\n", err)

		return exitFailed
	}

	return exitOK
}

// doctorCheckReport is the JSON wire shape of one doctor check outcome.
type doctorCheckReport struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// doctorReport is the JSON wire shape of the whole doctor run.
type doctorReport struct {
	Checks []doctorCheckReport `json:"checks"`
	Total  int                 `json:"total"`
	Failed int                 `json:"failed"`
}

// writeDoctorReport emits the JSON form of a doctor run; the error is
// already contextualized for direct printing.
func writeDoctorReport(checks []doctorCheck, failed int, stdout io.Writer) error {
	report := doctorReport{
		Checks: make([]doctorCheckReport, 0, len(checks)),
		Total:  len(checks),
		Failed: failed,
	}

	for _, check := range checks {
		report.Checks = append(report.Checks, doctorCheckReport{Name: check.name, OK: check.ok, Detail: check.detail})
	}

	encoder := jsontext.NewEncoder(stdout, jsontext.WithIndent("  "))

	if err := json.MarshalEncode(encoder, report); err != nil {
		return fmt.Errorf("encode doctor report: %w", err)
	}

	return nil
}

// runDoctorCommand checks config, directories, globs, and the model endpoint.
// Default output is human text; -json emits the same report machine-readable
// with the same exit-code contract.
func runDoctorCommand(args []string, stdout, stderr io.Writer) int {
	flagSet, configPath := newConfigFlagSet("doctor", stderr)

	asJSON := flagSet.Bool("json", false, "emit the report as machine-readable JSON")

	if err := flagSet.Parse(args); err != nil {
		return exitUsage
	}

	config, err := loadDaemonConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd doctor: %v\n", err)

		return exitFailed
	}

	checks := doctorChecks(context.Background(), config)

	failed := 0

	for _, check := range checks {
		if !check.ok {
			failed++
		}
	}

	if *asJSON {
		if err := writeDoctorReport(checks, failed, stdout); err != nil {
			fmt.Fprintf(stderr, "visionreviewd doctor: %v\n", err)

			return exitFailed
		}
	} else {
		for _, check := range checks {
			status := "ok"

			if !check.ok {
				status = "FAIL"
			}

			fmt.Fprintf(stdout, "%-4s %s: %s\n", status, check.name, check.detail)
		}

		fmt.Fprintf(stdout, "%d checks, %d failed\n", len(checks), failed)
	}

	if failed > 0 {
		return exitFailed
	}

	return exitOK
}

// configuredPipeline is an opened daemon workspace: the loaded config plus
// the review pipeline and event store built from it.
type configuredPipeline struct {
	config   reviewed.Config
	pipeline *reviewed.Pipeline
	store    *reviewed.Store
}

// failed reports whether opening stopped early, so the pipeline and store
// must not be used.
func (c configuredPipeline) failed() bool {
	return c.pipeline == nil
}

// openConfiguredPipeline parses the config flag, loads the config, and opens
// the pipeline plus its store. On failure the error was already reported to
// stderr and the returned code is the one to exit with. The caller owns
// closing the store via closeStore.
func openConfiguredPipeline(name string, args []string, stderr io.Writer) (configuredPipeline, int) {
	config, code, ok := parseConfigFlag(name, args, stderr)
	if !ok {
		var opened configuredPipeline

		return opened, code
	}

	pipeline, store, err := openPipeline(context.Background(), config)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd %s: %v\n", name, err)

		var opened configuredPipeline

		return opened, exitFailed
	}

	return configuredPipeline{config: config, pipeline: pipeline, store: store}, exitOK
}

// parseConfigFlag parses the -config flag shared by every daemon command
// and loads the config it points at. ok is false when the failure was
// already reported to stderr; exitCode is the code to return then.
func parseConfigFlag(name string, args []string, stderr io.Writer) (reviewed.Config, int, bool) {
	flagSet, configPath := newConfigFlagSet(name, stderr)

	if err := flagSet.Parse(args); err != nil {
		return reviewed.Config{}, exitUsage, false
	}

	config, err := loadDaemonConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "visionreviewd %s: %v\n", name, err)

		return reviewed.Config{}, exitFailed, false
	}

	return config, exitOK, true
}

// closeStore reports a store close failure under the command's name; defer
// it while the store is in use.
func closeStore(store *reviewed.Store, name string, stderr io.Writer) {
	if closeErr := store.Close(); closeErr != nil {
		fmt.Fprintf(stderr, "visionreviewd %s: close store: %v\n", name, closeErr)
	}
}

// doctorEndpointTimeout bounds the model endpoint probe. Deliberately
// DOUBLE the gate's 5s EndpointProbeTimeout (decision record T19.2): the
// gate runs every interval, so it must fail fast and skip cheaply; doctor
// is an operator diagnostic whose whole job is a confident verdict, so it
// trades a slower answer for fewer false "unhealthy" reports on a busy box.
const doctorEndpointTimeout = 10 * time.Second

// doctorEndpointName labels the model endpoint check in doctor output.
const doctorEndpointName = "model endpoint"

// doctorCheck is the outcome of one health probe.
type doctorCheck struct {
	name   string
	ok     bool
	detail string
}

// doctorChecks runs every probe: writability of both directories, glob match
// counts per project, journal readability, and the model endpoint's model
// list.
func doctorChecks(ctx context.Context, config reviewed.Config) []doctorCheck {
	checks := make([]doctorCheck, 0, len(config.Projects)+3)
	checks = append(checks, checkWritableDir("dataDir", config.DataDir))
	checks = append(checks, checkWritableDir("blobDir", reviewed.NewBlobStore(config.DataDir).Dir()))
	checks = append(checks, checkWritableDir("reviewsDir", config.ReviewsDir))
	checks = append(checks, checkProjectGlobs(config)...)
	checks = append(checks, checkJournal(ctx, config))
	checks = append(checks, checkModelEndpoint(ctx, config))

	return checks
}

// doctorJournalName labels the journal check in doctor output.
const doctorJournalName = "journal"

// doctorJournalLockWait bounds how long the journal probe waits for the
// lock before assuming a running daemon holds it.
const doctorJournalLockWait = 2 * time.Second

// checkJournal reads the whole event journal and folds every stream, so a
// format drift or corrupt row fails doctor with the offending event named.
// A journal held by a running daemon is skipped, not failed; a missing one
// is a fresh install.
func checkJournal(ctx context.Context, config reviewed.Config) doctorCheck {
	journal := reviewed.JournalPath(config.DataDir)

	if _, err := os.Stat(journal); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return doctorCheck{name: doctorJournalName, ok: true, detail: "no journal yet (fresh dataDir)"}
		}

		return doctorCheck{name: doctorJournalName, ok: false, detail: fmt.Sprintf("stat %s: %v", journal, err)}
	}

	if reviewed.JournalLockHeld(journal, doctorJournalLockWait) {
		return doctorCheck{name: doctorJournalName, ok: true, detail: "locked by a running daemon — deep read skipped"}
	}

	store, err := reviewed.OpenStore(journal, slog.Default())
	if err != nil {
		return doctorCheck{name: doctorJournalName, ok: false, detail: err.Error()}
	}

	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			fmt.Fprintf(os.Stderr, "visionreviewd doctor: close store: %v\n", closeErr)
		}
	}()

	events, err := store.AllEvents(ctx)
	if err != nil {
		return doctorCheck{name: doctorJournalName, ok: false, detail: err.Error()}
	}

	count, err := reviewed.VerifyJournalEvents(events)
	if err != nil {
		return doctorCheck{name: doctorJournalName, ok: false, detail: err.Error()}
	}

	return doctorCheck{name: doctorJournalName, ok: true, detail: fmt.Sprintf("%d events read and folded", count)}
}

// checkWritableDir probes that dir exists (or can be created) and a file can
// be written and removed inside it.
func checkWritableDir(name string, dir string) doctorCheck {
	if err := os.MkdirAll(dir, reviewed.ReviewsDirPermission); err != nil {
		return doctorCheck{name: name, ok: false, detail: fmt.Sprintf("create %s: %v", dir, err)}
	}

	probe := filepath.Join(dir, ".visionreviewd-doctor-probe")

	if err := os.WriteFile(probe, []byte("probe"), reviewed.ReviewsFilePermission); err != nil {
		return doctorCheck{name: name, ok: false, detail: fmt.Sprintf("write %s: %v", probe, err)}
	}

	if err := os.Remove(probe); err != nil {
		return doctorCheck{name: name, ok: false, detail: fmt.Sprintf("remove %s: %v", probe, err)}
	}

	return doctorCheck{name: name, ok: true, detail: dir}
}

// checkProjectGlobs counts how many screenshots every project's globs match.
// A project with zero matches is reported as failing: it would never be
// reviewed.
func checkProjectGlobs(config reviewed.Config) []doctorCheck {
	checks := make([]doctorCheck, 0, len(config.Projects))

	for _, project := range slices.Sorted(maps.Keys(config.Projects)) {
		total := 0

		for _, pattern := range config.Projects[project] {
			matches, err := filepath.Glob(pattern)
			if err != nil {
				checks = append(checks, doctorCheck{
					name:   "globs " + project,
					ok:     false,
					detail: fmt.Sprintf("pattern %s: %v", pattern, err),
				})

				continue
			}

			total += len(matches)
		}

		checks = append(checks, doctorCheck{
			name:   "globs " + project,
			ok:     total > 0,
			detail: fmt.Sprintf("%d screenshots match", total),
		})
	}

	return checks
}

// checkModelEndpoint probes {baseUrl}/models via the shared reviewd probe
// and verifies the configured model is offered.
func checkModelEndpoint(ctx context.Context, config reviewed.Config) doctorCheck {
	modelsURL := strings.TrimSuffix(config.BaseURL, "/") + "/models"

	if err := reviewed.ProbeModelEndpoint(ctx, config, doctorEndpointTimeout); err != nil {
		return doctorCheck{name: doctorEndpointName, ok: false, detail: err.Error()}
	}

	return doctorCheck{name: doctorEndpointName, ok: true, detail: config.Model + " listed at " + modelsURL}
}
