// Package storage provides document transactions and change notifications.
// Keys are collection/id pairs constructed by the application, never raw paths
// from clients. Only the server can access these documents.
package storage

import (
	"context"
	"encoding/json"
	"time"
)

type DB interface {
	Get(context.Context, string, any) (bool, error)
	// A transaction may retry. Read all documents before writing any of them.
	Run(context.Context, func(Tx) error) error
	// Watch delivers the current value and subsequent committed values. It may
	// coalesce updates. A nil value indicates a missing or expired document.
	Watch(context.Context, string, func([]byte) error) error
	Close() error
}

type Tx interface {
	Get(key string, dst any) (bool, error)
	// List returns unexpired documents in a small, server-selected collection.
	List(collection string) (map[string]json.RawMessage, error)
	Put(key string, value any, expiresAt time.Time) error
	Delete(key string) error
}

type document struct {
	Data      json.RawMessage `firestore:"data"`
	ExpiresAt time.Time       `firestore:"expiresAt,omitempty"`
}

func (d document) value() []byte {
	if !d.ExpiresAt.IsZero() && !time.Now().Before(d.ExpiresAt) {
		return nil
	}
	return d.Data
}

func decode(d document, dst any) (bool, error) {
	data := d.value()
	if data == nil {
		return false, nil
	}
	return true, json.Unmarshal(data, dst)
}
