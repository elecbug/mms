package storage

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"unicode/utf8"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type cloudDB struct{ client *firestore.Client }
type cloudTx struct {
	client *firestore.Client
	tx     *firestore.Transaction
}

// IsCanceled distinguishes a caller that went away from a storage failure.
// Firestore can return a gRPC status instead of the original context error.
func IsCanceled(ctx context.Context, err error) bool {
	return ctx.Err() == context.Canceled && (errors.Is(err, context.Canceled) || status.Code(err) == codes.Canceled)
}

func OpenFirestore(ctx context.Context, project, database string) (DB, error) {
	client, err := firestore.NewClientWithDatabase(ctx, project, database)
	if err != nil {
		return nil, err
	}
	return &cloudDB{client}, nil
}

func (f *cloudDB) Close() error { return f.client.Close() }

func (f *cloudDB) GetAll(ctx context.Context, dst map[string]any) error {
	return readBatch(f.client, dst, func(refs []*firestore.DocumentRef) ([]*firestore.DocumentSnapshot, error) {
		return f.client.GetAll(ctx, refs)
	})
}

func (t cloudTx) GetAll(dst map[string]any) error {
	return readBatch(t.client, dst, t.tx.GetAll)
}

func readBatch(client *firestore.Client, dst map[string]any, get func([]*firestore.DocumentRef) ([]*firestore.DocumentSnapshot, error)) error {
	if len(dst) == 0 {
		return nil
	}
	refs := make([]*firestore.DocumentRef, 0, len(dst))
	values := make([]any, 0, len(dst))
	for key, value := range dst {
		refs = append(refs, client.Doc(key))
		values = append(values, value)
	}
	// GetAll preserves request order even for missing documents.
	snapshots, err := get(refs)
	if err != nil {
		return err
	}
	for i, snapshot := range snapshots {
		if !snapshot.Exists() {
			continue
		}
		d, err := readRecord(snapshot, nil)
		if err != nil {
			return err
		}
		if _, _, err := decode(d, values[i]); err != nil {
			return err
		}
	}
	return nil
}

// Keep the payload opaque to Firestore. TTL uses a native timestamp field.
type cloudRecord struct {
	Data      []byte    `firestore:"data"`
	ExpiresAt time.Time `firestore:"expiresAt,omitempty"`
}

func readRecord(s *firestore.DocumentSnapshot, err error) (document, error) {
	if status.Code(err) == codes.NotFound {
		return document{}, nil
	}
	if err != nil {
		return document{}, err
	}
	if !s.Exists() {
		return document{}, nil
	}
	var r cloudRecord
	if err := s.DataTo(&r); err != nil {
		return document{}, err
	}
	return document{Data: r.Data, ExpiresAt: r.ExpiresAt}, nil
}

func (f *cloudDB) Get(ctx context.Context, key string, dst any) (bool, error) {
	d, err := readRecord(f.client.Doc(key).Get(ctx))
	if err != nil {
		return false, err
	}
	found, _, err := decode(d, dst)
	return found, err
}

func (f *cloudDB) Run(ctx context.Context, fn func(Tx) error) error {
	return f.client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return fn(cloudTx{f.client, tx})
	})
}

func (t cloudTx) Get(key string, dst any) (bool, error) {
	found, _, err := t.GetWithExpiry(key, dst)
	return found, err
}

func (t cloudTx) GetWithExpiry(key string, dst any) (bool, time.Time, error) {
	d, err := readRecord(t.tx.Get(t.client.Doc(key)))
	if err != nil {
		return false, time.Time{}, err
	}
	return decode(d, dst)
}

func (t cloudTx) List(collection string) (map[string]json.RawMessage, error) {
	return t.ListPrefix(collection, "")
}

// Compute the exclusive upper bound in document ID order. For example,
// every "mute-" ID sorts before "mute.", including non-ASCII suffixes.
func endOfPrefix(prefix string) string {
	id := []rune(prefix)
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == utf8.MaxRune {
			continue
		}
		id[i]++
		if id[i] == '/' { // A slash would start a new path segment.
			id[i]++
		}
		if !utf8.ValidRune(id[i]) {
			id[i] = 0xe000 // Skip the surrogate range.
		}
		return string(id[:i+1])
	}
	return ""
}

func (t cloudTx) ListPrefix(collection, prefix string) (map[string]json.RawMessage, error) {
	query := t.client.Collection(collection).Query
	if prefix != "" {
		query = query.OrderBy(firestore.DocumentID, firestore.Asc).StartAt(prefix)
		if end := endOfPrefix(prefix); end != "" {
			query = query.EndBefore(end)
		}
	}
	docs, err := t.tx.Documents(query).GetAll()
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(docs))
	for _, doc := range docs {
		d, err := readRecord(doc, nil)
		if err != nil {
			return nil, err
		}
		if value := d.value(); value != nil {
			out[collection+"/"+doc.Ref.ID] = value
		}
	}
	return out, nil
}

func (t cloudTx) Put(key string, value any, expiresAt time.Time) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return t.tx.Set(t.client.Doc(key), cloudRecord{Data: data, ExpiresAt: expiresAt})
}

func (t cloudTx) Delete(key string) error { return t.tx.Delete(t.client.Doc(key)) }

func (f *cloudDB) Watch(ctx context.Context, key string, emit func([]byte) error) error {
	it := f.client.Doc(key).Snapshots(ctx)
	defer it.Stop()
	for {
		s, err := it.Next()
		if err != nil {
			return err
		}
		d, err := readRecord(s, nil)
		if err != nil {
			return err
		}
		if err := emit(d.value()); err != nil {
			return err
		}
	}
}
