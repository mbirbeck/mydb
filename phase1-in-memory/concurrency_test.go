package mydb_test

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	mydb "github.com/mbirbeck/mydb/phase1-in-memory"
)

// Run these tests with go test -race.

// TestNoMixedValues has each writer store one repeated byte, so a value with
// two different bytes must be a mixture of two writes.
func TestNoMixedValues(t *testing.T) {
	const size, rounds = 4096, 1000
	s := newStore(t, mydb.Config{})
	if err := s.Set("k", bytes.Repeat([]byte{'A'}, size)); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for _, b := range []byte("ABCD") {
		wg.Go(func() { // writer
			value := bytes.Repeat([]byte{b}, size)
			for range rounds {
				if err := s.Set("k", value); err != nil {
					t.Errorf("Set: %v", err)
					return
				}
			}
		})
		wg.Go(func() { // reader
			for range rounds {
				v, err := s.Get("k")
				if err != nil {
					t.Errorf("Get: %v", err)
					return
				}
				if len(v) != size || bytes.Count(v, v[:1]) != size {
					t.Error("Get returned a mixture of two values")
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestOneSuccessfulDelete(t *testing.T) {
	const goroutines, rounds = 16, 500
	s := newStore(t, mydb.Config{})

	for range rounds {
		mustSet(t, s, "k", "v")

		var wg sync.WaitGroup
		var deleted atomic.Int64
		start := make(chan struct{})
		for range goroutines {
			wg.Go(func() {
				<-start
				err := s.Delete("k")
				if err == nil {
					deleted.Add(1)
				} else if !errors.Is(err, mydb.ErrNotFound) {
					t.Errorf("Delete: %v", err)
				}
			})
		}
		close(start)
		wg.Wait()

		if n := deleted.Load(); n != 1 {
			t.Fatalf("%d deletes succeeded, want 1", n)
		}
	}
}

// TestMixedStoreCalls tests that Set, Get and Delete work correctly when many
// goroutines call them at the same time on the same store. This ensures the
// locking is working correctly.
func TestMixedStoreCalls(t *testing.T) {
	const goroutines, rounds = 50, 200
	s := newStore(t, mydb.Config{})

	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			err := mixedStoreCalls(t, s, rounds)
			if err != nil {
				t.Errorf("mixedStoreCalls: %v", err)
			}
		})
	}
	wg.Wait()
}

// TestCloseDuringUse checks that Close is safe to use while other goroutines
// are using the store, and that calls made after Close get ErrClosed. The test
// is repeated for several rounds because each round is one chance to catch a
// problem in Close.
func TestCloseDuringUse(t *testing.T) {
	const goroutines, rounds = 10, 50

	for range rounds {
		s := newStore(t, mydb.Config{})
		var wg, started sync.WaitGroup

		started.Add(goroutines)
		for range goroutines {
			wg.Go(func() {
				// Start using the store.
				err := mixedStoreCalls(t, s, 1)
				if err != nil {
					t.Errorf("Failed to start using the store: %v", err)
				}
				started.Done()

				// Keep using the store until a call returns ErrClosed.
				for {
					err := mixedStoreCalls(t, s, 100)
					if err != nil {
						if !errors.Is(err, mydb.ErrClosed) {
							t.Errorf("using the store: %v", err)
						}
						break
					}

					// Let other goroutines run, so Close is not delayed.
					// This speeds up the test on one CPU.
					runtime.Gosched()
				}
			})
		}

		// Wait until all 10 goroutines have used the store.
		started.Wait()
		// Close the store while the goroutines are still using it.
		if err := s.Close(); err != nil {
			// The first Close must succeed, so any error is a failure.
			t.Errorf("Close: %v", err)
		}
		// Call Get now that Close has returned; it must return ErrClosed.
		if _, err := s.Get("key-0"); !errors.Is(err, mydb.ErrClosed) {
			// Get returned something else, so report what it was.
			t.Errorf("Get after Close: got error %v, want %v", err, mydb.ErrClosed)
		}
		// Wait for all 10 goroutines to finish before starting the next round.
		wg.Wait()
	}
}

// mixedStoreCalls calls Set, Get and Delete n times each on 10 shared keys.
// This function is designed to be called by multiple goroutines. Each call
// starts on a random key, so that some goroutines use different keys at the
// same time, and some use the same key.
func mixedStoreCalls(t *testing.T, s *mydb.Store, n int) error {
	start := rand.IntN(10) // a random number from 0 to 9

	for i := range n {
		// Begin with the key numbered start, then move to the next
		// key each time, going back to "key-0" after "key-9".
		key := fmt.Sprintf("key-%d", (start+i)%10)

		err := s.Set(key, []byte(key))
		if err != nil {
			return err
		}

		v, err := s.Get(key)
		if err != nil && !errors.Is(err, mydb.ErrNotFound) {
			return err
		}
		if err == nil && string(v) != key {
			t.Errorf("Get(%q) = %q", key, v)
		}

		err = s.Delete(key)
		if err != nil && !errors.Is(err, mydb.ErrNotFound) {
			return err
		}
	}
	return nil
}
