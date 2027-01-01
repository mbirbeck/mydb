package mydb_test

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"testing"

	mydb "github.com/mbirbeck/mydb/phase3-write-ahead-log"
)

var seedFlag = flag.Uint64("seed", 0, "seed for TestRandomOperations; 0 picks one at random")

// TestRandomOperations writes random values to a store and a plain map, deletes
// random keys from both, and checks that reading a key gives the same result
// from each. To repeat a failed run, pass its seed:
//
//	go test -run TestRandomOperations . -args -seed N
func TestRandomOperations(t *testing.T) {
	const operations, keys = 10_000, 50

	seed := *seedFlag
	if seed == 0 {
		seed = rand.Uint64()
	}
	t.Logf("seed %d", seed) // printed only on failure or with -v
	rng := rand.New(rand.NewPCG(seed, 0))

	store := newStore(t, mydb.Config{})
	goMap := make(map[string][]byte)

	checkGet := func(key string) {
		t.Helper()
		storeValue, err := store.Get(key)
		goMapValue, ok := goMap[key]
		if !ok {
			wantErr(t, "Get of a missing key", err, mydb.ErrNotFound)
			return
		}
		if err != nil || !bytes.Equal(storeValue, goMapValue) {
			t.Fatalf("Get(%q) = %q, %v; want %q", key, storeValue, err, goMapValue)
		}
	}

	for range operations {
		key := fmt.Sprintf("key-%d", rng.IntN(keys))
		switch rng.IntN(3) {
		case 0: // Get
			checkGet(key)
		case 1: // Set
			value := make([]byte, rng.IntN(20)) // sometimes empty
			for i := range value {
				value[i] = byte(rng.Uint32())
			}
			if err := store.Set(key, value); err != nil {
				t.Fatalf("Set(%q): %v", key, err)
			}
			goMap[key] = value
		case 2: // Delete
			var want error
			if _, ok := goMap[key]; !ok {
				want = mydb.ErrNotFound
			}
			if err := store.Delete(key); !errors.Is(err, want) {
				t.Fatalf("Delete(%q): got error %v, want %v", key, err, want)
			}
			delete(goMap, key)
		}
	}

	for i := range keys {
		checkGet(fmt.Sprintf("key-%d", i))
	}
}
