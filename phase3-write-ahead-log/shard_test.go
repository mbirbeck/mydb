package mydb

import (
	"fmt"
	"testing"
)

// TestKeysSpreadEvenly checks that no shard holds far more or fewer keys than
// the others. It is in package mydb so that it can see the private shards.
func TestKeysSpreadEvenly(t *testing.T) {
	const average = 1000 // keys per shard

	s, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for i := range shardCount * average {
		if err := s.Set(fmt.Sprintf("key-%d", i), []byte("value")); err != nil {
			t.Fatal(err)
		}
	}

	// The seed is random, so the counts vary by about 30 from run to run. These
	// limits are wide enough that only a real mistake should fail the test.
	for i := range s.shards {
		if n := len(s.shards[i].data); n < 800 || n > 1200 {
			t.Errorf("shard %d has %d keys, want 800 to 1200", i, n)
		}
	}
}
