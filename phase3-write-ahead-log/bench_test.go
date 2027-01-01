package mydb_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	mydb "github.com/mbirbeck/mydb/phase3-write-ahead-log"
)

// BenchmarkStore measures how long an average store call takes when many goroutines
// share one store. It does this for three mixes of reads and writes.
func BenchmarkStore(b *testing.B) {
	const keyCount, valueLength = 10_000, 100

	keys := make([]string, keyCount)
	for i := range keys {
		keys[i] = fmt.Sprintf("key-%d", i)
	}
	value := make([]byte, valueLength)

	for _, readPercent := range []int{100, 90, 50} {
		b.Run(fmt.Sprintf("reads=%d%%", readPercent), func(b *testing.B) {
			s := newStore(b, mydb.Config{})
			for _, key := range keys {
				if err := s.Set(key, value); err != nil {
					b.Fatal(err)
				}
			}

			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				rng := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
				for pb.Next() {
					key := keys[rng.IntN(keyCount)]
					var err error
					if rng.IntN(100) < readPercent {
						_, err = s.Get(key)
					} else {
						err = s.Set(key, value)
					}
					if err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
	}
}
