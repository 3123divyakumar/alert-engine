// Package store opens the engine's one data file. Every package keeps its own buckets in it, and everything that belongs
// together (an alert and the state that says it has fired) is written in one transaction.
package store

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.etcd.io/bbolt"
)

// Open opens the data file, and creates it with its folder the first time.
func Open(file string) (*bbolt.DB, error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return nil, fmt.Errorf("create data folder: %w", err)
	}
	// The timeout is for a new process that starts while the old one is still letting go of the file.
	db, err := bbolt.Open(file, 0o600, &bbolt.Options{Timeout: 10 * time.Second, FreelistType: bbolt.FreelistMapType})
	if err != nil {
		return nil, fmt.Errorf("open data file %s: %w", file, err)
	}
	return db, nil
}

// Bucket makes sure a bucket exists and returns its name.
func Bucket(db *bbolt.DB, name string) ([]byte, error) {
	err := db.Update(func(tx *bbolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists([]byte(name))
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("create bucket %s: %w", name, err)
	}
	return []byte(name), nil
}

// Key joins the parts of a key with zero bytes, which no part contains, so a prefix never matches a longer name.
func Key(parts ...string) []byte {
	size := len(parts)
	for _, part := range parts {
		size += len(part)
	}
	key := make([]byte, 0, size)
	for i, part := range parts {
		if i > 0 {
			key = append(key, 0)
		}
		key = append(key, part...)
	}
	return key
}

// Prefix is the start of every key that begins with these parts.
func Prefix(parts ...string) []byte { return append(Key(parts...), 0) }
