package mydb_test

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"testing"

	mydb "github.com/mbirbeck/mydb/phase1-in-memory"
)

var seedFlag = flag.Uint64("seed", 0, "seed for TestRandomOperations; 0 picks one at random")

// TestRandomOperations makes the same random calls on a store and a plain map,
// and checks that they always agree. To repeat a failed run, pass its seed:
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

	s := newStore(t, mydb.Config{})
	model := make(map[string][]byte)

	checkGet := func(key string) {
		t.Helper()
		got, err := s.Get(key)
		want, ok := model[key]
		if !ok {
			wantErr(t, "Get of a missing key", err, mydb.ErrNotFound)
			return
		}
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("Get(%q) = %q, %v; want %q", key, got, err, want)
		}
	}

	for range operations {
		key := fmt.Sprintf("key-%d", rng.IntN(keys))
		switch rng.IntN(3) {
		case 0:
			checkGet(key)
		case 1:
			value := make([]byte, rng.IntN(20)) // sometimes empty
			for i := range value {
				value[i] = byte(rng.Uint32())
			}
			if err := s.Set(key, value); err != nil {
				t.Fatalf("Set(%q): %v", key, err)
			}
			model[key] = value
		case 2:
			var want error
			if _, ok := model[key]; !ok {
				want = mydb.ErrNotFound
			}
			if err := s.Delete(key); !errors.Is(err, want) {
				t.Fatalf("Delete(%q): got error %v, want %v", key, err, want)
			}
			delete(model, key)
		}
	}

	for i := range keys {
		checkGet(fmt.Sprintf("key-%d", i))
	}
}
