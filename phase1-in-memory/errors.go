package mydb

import "errors"

var (
	// ErrNotFound means the key does not exist.
	ErrNotFound = errors.New("mydb: key not found")

	// ErrKeyTooLarge means the key is over its size limit.
	ErrKeyTooLarge = errors.New("mydb: key too large")

	// ErrValueTooLarge means the value is over its size limit.
	ErrValueTooLarge = errors.New("mydb: value too large")

	// ErrNilValue means the value to store is nil.
	ErrNilValue = errors.New("mydb: value is nil")

	// ErrEmptyKey means the key is empty.
	ErrEmptyKey = errors.New("mydb: key is empty")

	// ErrClosed means the database has been closed.
	ErrClosed = errors.New("mydb: database is closed")

	// ErrInvalidConfig means a limit in Config is negative.
	ErrInvalidConfig = errors.New("mydb: invalid config")
)
