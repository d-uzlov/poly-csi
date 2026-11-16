package voldb

import (
	"context"
)

type VolumeDatabase interface {
	// Cleanup disposes of this VolumeDatabase instance.
	// It does not affect any entries.
	Cleanup() error
	// CreateEntry fetches existing entry, or creates a new entry if necessary.
	CreateEntry(ctx context.Context, name string) (Entry, error)
	// FindEntry fetches existing entry, or returns an error if entry does not exist.
	FindEntry(ctx context.Context, name string) (Entry, error)
}

type Entry interface {
	SetData(ctx context.Context, data []byte) error
	GetData(ctx context.Context) ([]byte, error)
	Delete(ctx context.Context) error
}
