package reviewed

import (
	"context"
	"testing"

	bolt "go.etcd.io/bbolt"
)

func TestScratchProbeGoldenFixture(t *testing.T) {
	path := copyGoldenFixture(t)

	db, err := bolt.Open(path, 0o600, &bolt.Options{ReadOnly: true})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()

	err = db.View(func(tx *bolt.Tx) error {
		return tx.ForEach(func(name []byte, b *bolt.Bucket) error {
			t.Logf("bucket %q stats: keys=%d", name, b.Stats().KeyN)

			return b.ForEach(func(k, _ []byte) error {
				t.Logf("  key %q", k)

				return nil
			})
		})
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}

	store, err := OpenStore(path, quietLogger())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = store.Close() }()

	events, err := store.AllEvents(context.Background())
	if err != nil {
		t.Fatalf("all events: %v", err)
	}

	t.Logf("AllEvents count = %d", len(events))
	for _, evt := range events {
		t.Logf("  evt type=%s streamType=%s streamID=%q version=%d", evt.Type(), evt.StreamType(), evt.StreamID().Get(), evt.Version())
	}

	state, version, err := store.LoadView(context.Background(), goldenProject1, goldenView1)
	t.Logf("LoadView: state=%+v version=%d err=%v", state, version, err)
}
