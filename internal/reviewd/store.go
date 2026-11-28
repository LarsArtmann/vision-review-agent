package reviewed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/larsartmann/go-cqrs-lite/decider/v4"
	"github.com/larsartmann/go-cqrs-lite/event/v4"
	"github.com/larsartmann/go-cqrs-lite/id/v4"
	cqrsbbolt "github.com/larsartmann/go-cqrs-lite/storage/bbolt/v4"
	bolt "go.etcd.io/bbolt"
	bbolterrors "go.etcd.io/bbolt/errors"
)

// StreamTypeView is the single stream type visionreviewd records: one View
// stream per project:Page--theme--viewport.
const StreamTypeView = "View"

// ViewState is the folded state of one view stream: what the latest capture
// is, whether the model reviewed it, and the score trend.
type ViewState struct {
	SHA256     string
	BlobPath   string
	CapturedAt time.Time
	Captures   int

	// ReviewedSHA is the hash LastReview belongs to; empty right after a new
	// capture arrived.
	ReviewedSHA string

	LastReview *Reviewed
	LastScore  int
	PrevScore  int
	Reviews    int

	Comparisons int

	// UnknownEvents counts events the fold did not recognize. A nonzero value
	// means the journal carries event kinds newer than this binary knows; the
	// events are skipped so old logs stay replayable, and the counter makes the
	// skip visible instead of silent.
	UnknownEvents int
}

// NeedsReview reports whether the current capture has no review yet.
func (v ViewState) NeedsReview() bool {
	return v.Captures > 0 && v.ReviewedSHA != v.SHA256
}

// UpdatedAt reports when the view's INDEX row last changed: the review time
// when the current capture was reviewed, else its capture time. Both the
// pipeline's INDEX refresh and Replay derive from it, so replay stays
// byte-identical.
func (v ViewState) UpdatedAt() time.Time {
	if v.LastReview != nil && v.ReviewedSHA == v.SHA256 && v.LastReview.ReviewedAt.After(v.CapturedAt) {
		return v.LastReview.ReviewedAt
	}

	return v.CapturedAt
}

// ApplyViewState folds one event into a view state. Unknown event types are
// ignored so old logs stay replayable after new event kinds appear.
//
//cqrs-lint:ignore(B005) the switch-with-default is deliberate: the fold tolerates unknown event kinds (decision D1, 2026-10-31); decider.StrictApply would error on newer journals and break lifetime replayability
func ApplyViewState(state ViewState, evt event.Event) (ViewState, error) {
	switch evt.Type() {
	case EventViewCaptured:
		captured, err := event.DecodePayloadAuto[Captured](evt)
		if err != nil {
			return state, fmt.Errorf("decode %s: %w", EventViewCaptured, err)
		}

		state.SHA256 = captured.SHA256
		state.BlobPath = captured.BlobPath
		state.CapturedAt = captured.CapturedAt
		state.Captures++
		state.ReviewedSHA = ""
	case EventViewReviewed:
		reviewed, err := event.DecodePayloadAuto[Reviewed](evt)
		if err != nil {
			return state, fmt.Errorf("decode %s: %w", EventViewReviewed, err)
		}

		state.ReviewedSHA = reviewed.SHA256
		state.PrevScore = state.LastScore
		state.LastScore = reviewed.Score
		review := reviewed
		state.LastReview = &review
		state.Reviews++
	case EventViewCompared:
		//cqrs-lint:ignore(C010) the payload is unused by design — the fold only counts the comparison; the error IS checked on the next line
		_, err := event.DecodePayloadAuto[Compared](evt)
		if err != nil {
			return state, fmt.Errorf("decode %s: %w", EventViewCompared, err)
		}

		state.Comparisons++
	default:
		// Tolerate-and-ignore (decision D1, 2026-10-31): journals are a lifetime
		// asset, so an old binary must fold a newer journal instead of erroring on
		// event kinds it does not know. The UnknownEvents counter keeps the skip
		// observable for callers that want to surface it.
		state.UnknownEvents++
	}

	return state, nil
}

// initialViewState returns the explicit zero state every view stream starts
// from: no capture yet and both score slots unknown (not zero).
func initialViewState() ViewState {
	return ViewState{
		SHA256:        "",
		BlobPath:      "",
		CapturedAt:    time.Time{},
		Captures:      0,
		ReviewedSHA:   "",
		LastReview:    nil,
		LastScore:     ScoreUnknown,
		PrevScore:     ScoreUnknown,
		Reviews:       0,
		Comparisons:   0,
		UnknownEvents: 0,
	}
}

// Store is the event-sourced view history on bbolt.
type Store struct {
	backend     *cqrsbbolt.Backend
	repo        *decider.Repository[ViewState]
	journalPath string
}

// JournalFile returns the journal file this store was opened from.
func (s *Store) JournalFile() string {
	return s.journalPath
}

// JournalPath returns the event-store file inside dataDir.
func JournalPath(dataDir string) string {
	return filepath.Join(dataDir, "events.db")
}

// DefaultBackupLockTimeout bounds how long the backup command waits for the
// journal lock before reporting that the daemon is still running.
const DefaultBackupLockTimeout = 5 * time.Second

// journalFilePermission is the file mode used when opening the journal for
// a read-only snapshot.
const journalFilePermission = 0o600

// JournalLockHeld reports whether the journal at path is held by a
// read-write opener (typically a running daemon). It waits up to within for
// the lock before giving up; a missing journal counts as unlocked. A journal
// that is broken (unreadable meta pages) also counts as unlocked, so callers
// surface the real open error instead of blaming a phantom lock holder.
func JournalLockHeld(path string, within time.Duration) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}

	opts := &bolt.Options{ReadOnly: true, Timeout: within} //nolint:exhaustruct_v5 // zero opts intentional

	db, err := bolt.Open(path, journalFilePermission, opts)
	if err != nil {
		return errors.Is(err, bbolterrors.ErrTimeout)
	}

	defer func() { _ = db.Close() }()

	return false
}

// VerifyJournalEvents folds every event of a journal dump from its initial
// state, proving each row deserializes and each payload decodes. It returns
// the event count; a corrupt row fails with its index, type, and stream.
func VerifyJournalEvents(events []event.Event) (int, error) {
	folds := make(map[id.StreamID]ViewState, len(events))

	for i, evt := range events {
		state, ok := folds[evt.StreamID()]
		if !ok {
			state = initialViewState()
		}

		next, err := ApplyViewState(state, evt)
		if err != nil {
			return i, fmt.Errorf("event %d (%s on %s): %w", i, evt.Type(), evt.StreamID(), err)
		}

		folds[evt.StreamID()] = next
	}

	return len(events), nil
}

// OpenStore opens (creating if needed) the event store at path.
func OpenStore(path string, logger *slog.Logger) (*Store, error) {
	if err := ensureParentDir(path); err != nil {
		return nil, err
	}

	backend, err := cqrsbbolt.Open(path, logger)
	if err != nil {
		return nil, fmt.Errorf("open event store %s: %w", path, err)
	}

	//cqrs-lint:ignore(A017,B025) snapshots and state caches are declined with measured evidence: streams are per-view and short, replay costs ~15.6 ms/1k events (docs/status/2026-09-07_22-15_perf-baseline-m14.md); revisit triggers live in docs/DEPS.md
	//cqrs-lint:ignore(B013) the daemon appends domain events directly from the pipeline pass — there are no commands to correlate; traceability lives in the payloads (Capture.SourcePath, Compared SHA pair)
	repo, err := decider.NewRepository(backend.EventStore(), nil, decider.Decider[ViewState]{
		Initial: initialViewState(),
		Apply:   ApplyViewState,
	})
	if err != nil {
		if closeErr := backend.Close(); closeErr != nil {
			return nil, errors.Join(fmt.Errorf("build view repository: %w", err), closeErr)
		}

		return nil, fmt.Errorf("build view repository: %w", err)
	}

	return &Store{backend: backend, repo: repo, journalPath: path}, nil
}

// OpenStore opens (creating if needed) the event store at path.
//
// There is deliberately no read-only variant on Store: upstream's OpenWith
// unconditionally creates buckets, which a read-only bbolt database
// rejects. BackupJournalFile opens the journal read-only with raw bbolt
// instead.

// Close releases the underlying bbolt database.
func (s *Store) Close() error {
	if err := s.backend.Close(); err != nil {
		return fmt.Errorf("close event store: %w", err)
	}

	return nil
}

// Backup writes a consistent snapshot of the whole event store to w using a
// bbolt read transaction (tx.WriteTo). The output is byte-for-byte openable
// with OpenStore. Run it before dependency upgrades that touch the journal
// layer.
func (s *Store) Backup(_ context.Context, w io.Writer) error {
	err := s.backend.DB().View(func(tx *bolt.Tx) error {
		if _, err := tx.WriteTo(w); err != nil {
			return fmt.Errorf("copy database pages: %w", err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("backup event store: %w", err)
	}

	return nil
}

// BackupJournalFile snapshots the journal at path into w inside a single
// bbolt read transaction, via a read-only handle that never writes and
// never creates the file. bbolt allows exactly ONE read-write handle, and
// the daemon holds it while running — so back up with the daemon stopped.
// The lock timeout bounds how long a held journal blocks the snapshot.
func BackupJournalFile(path string, w io.Writer, lockTimeout time.Duration) error {
	opts := &bolt.Options{ReadOnly: true, Timeout: lockTimeout} //nolint:exhaustruct_v5 // zero opts intentional

	snapshotDB, err := bolt.Open(path, journalFilePermission, opts)
	if err != nil {
		return fmt.Errorf("open event store %s read-only: %w", path, err)
	}

	defer func() { _ = snapshotDB.Close() }()

	err = snapshotDB.View(func(tx *bolt.Tx) error {
		if _, err := tx.WriteTo(w); err != nil {
			return fmt.Errorf("copy database pages: %w", err)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("backup event store: %w", err)
	}

	return nil
}

// RecordCapture appends a view.captured event.
func (s *Store) RecordCapture(ctx context.Context, project string, viewKey ViewKey, payload Captured) error {
	return s.record(ctx, project, viewKey, EventViewCaptured, payload)
}

// RecordReview appends a view.reviewed event.
func (s *Store) RecordReview(ctx context.Context, project string, viewKey ViewKey, payload Reviewed) error {
	return s.record(ctx, project, viewKey, EventViewReviewed, payload)
}

// RecordComparison appends a view.compared event.
func (s *Store) RecordComparison(ctx context.Context, project string, viewKey ViewKey, payload Compared) error {
	return s.record(ctx, project, viewKey, EventViewCompared, payload)
}

// LoadView folds a view's stream into its current state.
func (s *Store) LoadView(ctx context.Context, project string, viewKey ViewKey) (ViewState, event.Version, error) {
	streamID, streamType, err := viewStream(project, viewKey)
	if err != nil {
		return ViewState{}, 0, err
	}

	state, version, err := s.repo.LoadRef(ctx, id.NewStreamRef(streamType, streamID))
	if err != nil {
		return ViewState{}, 0, fmt.Errorf("load view %s: %w", streamID, err)
	}

	return state, version, nil
}

// ViewEvents returns the raw event history of one view.
func (s *Store) ViewEvents(ctx context.Context, project string, viewKey ViewKey) ([]event.Event, error) {
	streamID, streamType, err := viewStream(project, viewKey)
	if err != nil {
		return nil, err
	}

	events, err := s.backend.EventStore().Load(ctx, id.NewStreamRef(streamType, streamID))
	if err != nil {
		return nil, fmt.Errorf("load events for %s: %w", streamID, err)
	}

	return events, nil
}

// AllEvents reads the complete journal across all streams, ordered by
// occurrence.
func (s *Store) AllEvents(ctx context.Context) ([]event.Event, error) {
	events, err := s.backend.EventStore().ReadAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("read journal: %w", err)
	}

	return events, nil
}

func (s *Store) record(
	ctx context.Context,
	project string,
	viewKey ViewKey,
	eventType string,
	payload any,
) error {
	streamID, streamType, err := viewStream(project, viewKey)
	if err != nil {
		return err
	}

	err = s.repo.ExecuteRef(
		ctx,
		id.NewStreamRef(streamType, streamID),
		func(_ ViewState, version event.Version) ([]event.Event, error) {
			return event.Single(event.Type(eventType), streamID, streamType, version.Increment(), payload)
		},
	)
	if err != nil {
		return fmt.Errorf("record %s on %s: %w", eventType, streamID, err)
	}

	return nil
}

func viewStream(project string, viewKey ViewKey) (id.StreamID, id.StreamType, error) {
	streamID, err := ViewStreamID(project, viewKey)
	if err != nil {
		var zeroType id.StreamType

		return id.StreamID{}, zeroType, err
	}

	streamType, err := id.ParseStreamType(StreamTypeView)
	if err != nil {
		var zeroType id.StreamType

		return id.StreamID{}, zeroType, fmt.Errorf("parse stream type: %w", err)
	}

	return streamID, streamType, nil
}

func ensureParentDir(path string) error {
	parent := filepath.Dir(path)

	if err := os.MkdirAll(parent, blobDirPermission); err != nil {
		return fmt.Errorf("create event store dir %s: %w", parent, err)
	}

	return nil
}
