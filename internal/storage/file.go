package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
)

type fileDB struct {
	db        *bolt.DB
	mu        sync.Mutex
	listeners map[string]map[chan struct{}]struct{}
	nextSweep time.Time
}

type fileTx struct {
	ctx     context.Context
	bucket  *bolt.Bucket
	changed []string
}

var records = []byte("mms")

func OpenFile(path string) (DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: 2 * time.Second})
	if err != nil {
		return nil, err
	}
	if err = db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(records)
		return err
	}); err != nil {
		db.Close()
		return nil, err
	}
	return &fileDB{db: db, listeners: make(map[string]map[chan struct{}]struct{})}, nil
}

func (f *fileDB) Close() error { return f.db.Close() }

func (f *fileDB) GetAll(ctx context.Context, dst map[string]any) error {
	return f.db.View(func(tx *bolt.Tx) error {
		t := fileTx{ctx: ctx, bucket: tx.Bucket(records)}
		return t.GetAll(dst)
	})
}

func (t *fileTx) GetAll(dst map[string]any) error {
	for key, value := range dst {
		if err := t.ctx.Err(); err != nil {
			return err
		}
		if _, err := t.Get(key, value); err != nil {
			return err
		}
	}
	return nil
}

func (f *fileDB) Get(ctx context.Context, key string, dst any) (found bool, err error) {
	if err = ctx.Err(); err != nil {
		return
	}
	err = f.db.View(func(tx *bolt.Tx) error {
		t := fileTx{ctx: ctx, bucket: tx.Bucket(records)}
		var e error
		found, e = t.Get(key, dst)
		return e
	})
	return
}

func (t *fileTx) Get(key string, dst any) (bool, error) {
	found, _, err := t.GetWithExpiry(key, dst)
	return found, err
}

func (t *fileTx) GetWithExpiry(key string, dst any) (bool, time.Time, error) {
	raw := t.bucket.Get([]byte(key))
	if raw == nil {
		return false, time.Time{}, nil
	}
	var d document
	if err := json.Unmarshal(raw, &d); err != nil {
		return false, time.Time{}, err
	}
	return decode(d, dst)
}

func (t *fileTx) List(collection string) (map[string]json.RawMessage, error) {
	return t.ListPrefix(collection, "")
}

func (t *fileTx) ListPrefix(collection, prefix string) (map[string]json.RawMessage, error) {
	start := []byte(collection + "/" + prefix)
	out := make(map[string]json.RawMessage)
	cursor := t.bucket.Cursor()
	for k, buf := cursor.Seek(start); bytes.HasPrefix(k, start); k, buf = cursor.Next() {
		var d document
		if err := json.Unmarshal(buf, &d); err != nil {
			return nil, err
		}
		if value := d.value(); value != nil {
			out[string(k)] = value
		}
	}
	return out, nil
}

func (t *fileTx) Put(key string, value any, expiresAt time.Time) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	buf, err := json.Marshal(document{Data: data, ExpiresAt: expiresAt})
	if err != nil {
		return err
	}
	t.changed = append(t.changed, key)
	return t.bucket.Put([]byte(key), buf)
}

func (t *fileTx) Delete(key string) error {
	t.changed = append(t.changed, key)
	return t.bucket.Delete([]byte(key))
}

func (f *fileDB) Run(ctx context.Context, fn func(Tx) error) error {
	var changed []string
	err := f.db.Update(func(tx *bolt.Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		t := &fileTx{ctx: ctx, bucket: tx.Bucket(records)}
		if err := fn(t); err != nil {
			return err
		}
		if time.Now().After(f.nextSweep) {
			// Opportunistic cleanup, independent of logical expiration on reads.
			var expired []string
			if err := t.bucket.ForEach(func(k, v []byte) error {
				var d struct{ ExpiresAt time.Time }
				if err := json.Unmarshal(v, &d); err != nil {
					return err
				}
				if !d.ExpiresAt.IsZero() && !time.Now().Before(d.ExpiresAt) {
					expired = append(expired, string(k))
				}
				return nil
			}); err != nil {
				return err
			}
			for _, k := range expired {
				if err := t.Delete(k); err != nil {
					return err
				}
			}
			f.nextSweep = time.Now().Add(10 * time.Minute)
		}
		changed = t.changed
		return ctx.Err()
	})
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, key := range changed {
		for ch := range f.listeners[key] {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
	return nil
}

func (f *fileDB) Watch(ctx context.Context, key string, emit func([]byte) error) error {
	ch := make(chan struct{}, 1)
	ch <- struct{}{}
	f.mu.Lock()
	if f.listeners[key] == nil {
		f.listeners[key] = make(map[chan struct{}]struct{})
	}
	f.listeners[key][ch] = struct{}{}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.listeners[key], ch)
		if len(f.listeners[key]) == 0 {
			delete(f.listeners, key)
		}
		f.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ch:
			var value json.RawMessage
			if _, err := f.Get(ctx, key, &value); err != nil {
				return err
			}
			if err := emit(value); err != nil {
				return err
			}
		}
	}
}
