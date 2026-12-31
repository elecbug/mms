package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func TestBatchRead(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			var db DB
			var err error
			if backend == "file" {
				db, err = OpenFile(filepath.Join(t.TempDir(), "batch.db"))
			} else {
				if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
					t.Skip("requires Firestore emulator")
				}
				db, err = OpenFirestore(ctx, fmt.Sprintf("demo-mms-%x", time.Now().UnixNano()), "mms-game")
			}
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := db.Run(ctx, func(tx Tx) error {
				if err := tx.Put("batch/head", 42, time.Time{}); err != nil {
					return err
				}
				return tx.Put("batch/post", "hello", time.Time{})
			}); err != nil {
				t.Fatal(err)
			}
			if err := db.Run(ctx, func(tx Tx) error {
				return tx.Put("batch/expired", 99, time.Now().Add(-time.Hour))
			}); err != nil {
				t.Fatal(err)
			}
			var head, expired, missing int
			var post string
			err = db.GetAll(ctx, map[string]any{"batch/head": &head, "batch/post": &post, "batch/expired": &expired, "batch/missing": &missing})
			if err != nil || head != 42 || post != "hello" || expired != 0 || missing != 0 {
				t.Fatal(head, post, expired, missing, err)
			}
			// The transaction must read the same values, preserve absence
			// and be able to write a result based on the whole batch.
			if err := db.Run(ctx, func(tx Tx) error {
				var head int
				var post string
				var expired, missing *int
				if err := tx.GetAll(nil); err != nil {
					return err
				}
				if err := tx.GetAll(map[string]any{"batch/head": &head, "batch/post": &post, "batch/expired": &expired, "batch/missing": &missing}); err != nil {
					return err
				}
				if head != 42 || post != "hello" || expired != nil || missing != nil {
					return errors.New("unexpected transaction batch")
				}
				return tx.Put("batch/result", head+len(post), time.Time{})
			}); err != nil {
				t.Fatal(err)
			}
			var result int
			if _, err := db.Get(ctx, "batch/result", &result); err != nil || result != 47 {
				t.Fatal(result, err)
			}
			if err := db.Run(ctx, func(tx Tx) error {
				return tx.GetAll(map[string]any{"batch/post": &head})
			}); err == nil {
				t.Fatal("transaction decode error was ignored")
			}
			if err := db.GetAll(ctx, map[string]any{"batch/post": &head}); err == nil {
				t.Fatal("decode error was ignored")
			}
			if err := db.GetAll(ctx, nil); err != nil {
				t.Fatal(err)
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if err := db.GetAll(canceled, map[string]any{"batch/head": &head}); err == nil {
				t.Fatal("canceled read succeeded")
			}
		})
	}
}

func TestListPrefix(t *testing.T) {
	for _, backend := range []string{"file", "firestore"} {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			var db DB
			var err error
			if backend == "file" {
				db, err = OpenFile(filepath.Join(t.TempDir(), "prefix.db"))
			} else {
				if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
					t.Skip("requires Firestore emulator")
				}
				db, err = OpenFirestore(ctx, fmt.Sprintf("demo-mms-%x", time.Now().UnixNano()), "mms-game")
			}
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if err := db.Run(ctx, func(tx Tx) error {
				for _, key := range []string{"mod/mute", "mod/mute-", "mod/mute-🐱", "mod/mute.",
					"mod/suspend-id", "mod/member-id", "other/mute-id"} {
					if err := tx.Put(key, key, time.Time{}); err != nil {
						return err
					}
				}
				return tx.Put("mod/mute-id", "active", time.Now().Add(time.Hour))
			}); err != nil {
				t.Fatal(err)
			}
			// The file sweep already ran. This row still exists physically.
			if err := db.Run(ctx, func(tx Tx) error {
				return tx.Put("mod/mute-expired", "expired", time.Now().Add(-time.Second))
			}); err != nil {
				t.Fatal(err)
			}
			if err := db.Run(ctx, func(tx Tx) error {
				mutes, err := tx.ListPrefix("mod", "mute-")
				if err != nil || len(mutes) != 3 || string(mutes["mod/mute-id"]) != `"active"` ||
					mutes["mod/mute-"] == nil || mutes["mod/mute-🐱"] == nil {
					return fmt.Errorf("unexpected mute records %v: %v", mutes, err)
				}
				empty, err := tx.ListPrefix("mod", "missing-")
				if err != nil || len(empty) != 0 {
					return fmt.Errorf("unexpected missing records %v: %v", empty, err)
				}
				all, err := tx.List("mod")
				if err != nil || len(all) != 7 || all["mod/mute-expired"] != nil {
					return fmt.Errorf("unexpected collection %v: %v", all, err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestEndOfPrefix(t *testing.T) {
	for prefix, want := range map[string]string{
		"mute-": "mute.", "suspend-": "suspend.", "key.": "key0", "가": "각",
		"x\U0010ffff": "y", "\U0010ffff": "", "\ud7ff": "\ue000",
	} {
		if got := endOfPrefix(prefix); got != want {
			t.Errorf("endOfPrefix(%q) = %q, want %q", prefix, got, want)
		}
	}
}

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
