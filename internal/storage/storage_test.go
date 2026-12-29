package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestGetWithExpiryPreservesDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db, err := OpenFile(filepath.Join(t.TempDir(), "expiry.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		const key = "mms_rooms/test"
		until := time.Now().Add(time.Hour)
		if err := db.Run(t.Context(), func(tx Tx) error { return tx.Put(key, "original", until) }); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Minute)
		if err := db.Run(t.Context(), func(tx Tx) error {
			var data string
			ok, expiry, err := tx.GetWithExpiry(key, &data)
			if err != nil || !ok || data != "original" || !expiry.Equal(until) {
				return errors.New("missing original value or deadline")
			}
			return tx.Put(key, "updated", expiry)
		}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Minute)
		if err := db.Run(t.Context(), func(tx Tx) error {
			var data string
			ok, expiry, err := tx.GetWithExpiry(key, &data)
			if ok || !expiry.IsZero() || data != "" {
				return errors.New("expired document still available")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestFileTransactionsAndRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "data", "mms.db")
	db, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const key = "mms_rooms/a"
	rollback := errors.New("abort")
	err = db.Run(ctx, func(tx Tx) error {
		if err := tx.Put(key, "uncommitted", time.Time{}); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal("transaction did not return abort")
	}
	var value string
	if found, err := db.Get(ctx, key, &value); err != nil || found {
		t.Fatal("read rolled-back write")
	}
	if err := db.Run(ctx, func(tx Tx) error { return tx.Put(key, "kept", time.Time{}) }); err != nil {
		t.Fatal(err)
	}
	if err := db.Run(ctx, func(tx Tx) error { return tx.Put("mms_sessions/expired", 1, time.Now().Add(-time.Second)) }); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if ok, err := db.Get(ctx, key, &value); err != nil || !ok || value != "kept" {
		t.Fatalf("missing after restart: %q %v", value, err)
	}
	var n int
	if ok, err := db.Get(ctx, "mms_sessions/expired", &n); ok || err != nil {
		t.Fatalf("read expired record: %d %v", n, err)
	}
	if err := db.Run(ctx, func(tx Tx) error {
		ok, err := tx.Get("mms_sessions/expired", &n)
		if ok {
			return errors.New("expired read in transaction")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestFileWatchCoalescesAndStops(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	db, err := OpenFile(filepath.Join(t.TempDir(), "watch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const key = "mms_rooms/test"
	ch := make(chan string)
	done := make(chan error, 1)
	go func() {
		done <- db.Watch(ctx, key, func(data []byte) error {
			select {
			case ch <- string(data):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	next := func() string {
		t.Helper()
		select {
		case value := <-ch:
			return value
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return ""
	}
	if value := next(); value != "" {
		t.Fatalf("initial value: %q", value)
	}
	for i := 1; i <= 12; i++ {
		if err := db.Run(ctx, func(tx Tx) error { return tx.Put(key, i, time.Time{}) }); err != nil {
			t.Fatal(err)
		}
	}
	for next() != "12" {
	}
	if err := db.Run(ctx, func(tx Tx) error { return tx.Delete(key) }); err != nil {
		t.Fatal(err)
	}
	for next() != "" {
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if len(db.(*fileDB).listeners) > 0 {
		t.Fatal("leaked watch")
	}
}
