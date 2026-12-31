package mydb_test

import (
	"errors"
	"strings"
	"testing"

	mydb "github.com/mbirbeck/mydb/phase1-in-memory"
)

// newStore creates a store that is closed when the test ends.
func newStore(t testing.TB, cfg mydb.Config) *mydb.Store {
	t.Helper()
	s, err := mydb.New(cfg)
	if err != nil {
		t.Fatalf("New(%+v): %v", cfg, err)
	}
	t.Cleanup(func() { s.Close() }) // ErrClosed is fine: the test may have closed it
	return s
}

func mustSet(t testing.TB, s *mydb.Store, key, value string) {
	t.Helper()
	if err := s.Set(key, []byte(value)); err != nil {
		t.Fatalf("Set(%.20q): %v", key, err)
	}
}

func wantValue(t testing.TB, s *mydb.Store, key, want string) {
	t.Helper()
	got, err := s.Get(key)
	if err != nil {
		t.Fatalf("Get(%.20q): %v", key, err)
	}
	if string(got) != want {
		t.Fatalf("Get(%.20q) = %.20q (%d bytes), want %.20q (%d bytes)", key, got, len(got), want, len(want))
	}
}

func wantErr(t testing.TB, call string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("%s: got error %v, want %v", call, got, want)
	}
}

func wantMissing(t testing.TB, s *mydb.Store, key string) {
	t.Helper()
	_, err := s.Get(key)
	wantErr(t, "Get", err, mydb.ErrNotFound)
}

// Functional area tests

func TestGet(t *testing.T) {
	s := newStore(t, mydb.Config{})
	wantMissing(t, s, "a")
	mustSet(t, s, "a", "1")
	wantValue(t, s, "a", "1")
}

func TestSet(t *testing.T) {
	s := newStore(t, mydb.Config{})
	mustSet(t, s, "a", "1")
	mustSet(t, s, "b", "2")
	mustSet(t, s, "a", "replaced")
	wantValue(t, s, "a", "replaced")
	wantValue(t, s, "b", "2")
}

func TestDelete(t *testing.T) {
	s := newStore(t, mydb.Config{})
	mustSet(t, s, "a", "1")
	mustSet(t, s, "b", "2")
	if err := s.Delete("a"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	wantMissing(t, s, "a")
	wantValue(t, s, "b", "2")

	mustSet(t, s, "a", "again")
	wantValue(t, s, "a", "again")
}

func TestCopying(t *testing.T) {
	t.Run("slice passed to Set", func(t *testing.T) {
		s := newStore(t, mydb.Config{})
		in := []byte("value")
		if err := s.Set("a", in); err != nil {
			t.Fatal(err)
		}
		in[0] = 'X'
		wantValue(t, s, "a", "value")
	})

	t.Run("slice returned by Get", func(t *testing.T) {
		s := newStore(t, mydb.Config{})
		mustSet(t, s, "a", "value")
		out, err := s.Get("a")
		if err != nil {
			t.Fatal(err)
		}
		out[0] = 'X'
		wantValue(t, s, "a", "value")
	})
}

func TestLimits(t *testing.T) {
	tests := []struct {
		name             string
		cfg              mydb.Config
		maxKey, maxValue int
	}{
		{"custom", mydb.Config{MaxKeyBytes: 4, MaxValueBytes: 8}, 4, 8},
		{"defaults", mydb.Config{}, 1024, 1048576},
		{"only key limit", mydb.Config{MaxKeyBytes: 4}, 4, 1048576},
		{"only value limit", mydb.Config{MaxValueBytes: 8}, 1024, 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newStore(t, tt.cfg)
			key := strings.Repeat("k", tt.maxKey)
			value := strings.Repeat("v", tt.maxValue)

			// Exactly at both limits.
			mustSet(t, s, key, value)
			wantValue(t, s, key, value)

			// Value one byte over.
			err := s.Set(key, []byte(value+"v"))
			wantErr(t, "Set with a large value", err, mydb.ErrValueTooLarge)
			wantValue(t, s, key, value)

			// Key one byte over.
			longKey := key + "k"
			wantErr(t, "Set with a large key", s.Set(longKey, []byte("x")), mydb.ErrKeyTooLarge)
			_, err = s.Get(longKey)
			wantErr(t, "Get with a large key", err, mydb.ErrKeyTooLarge)
			wantErr(t, "Delete with a large key", s.Delete(longKey), mydb.ErrKeyTooLarge)
			wantValue(t, s, key, value)

			if err := s.Delete(key); err != nil {
				t.Fatalf("Delete with a key at the limit: %v", err)
			}
		})
	}
}

func TestClosing(t *testing.T) {
	s := newStore(t, mydb.Config{})
	mustSet(t, s, "a", "1")
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err := s.Get("a")
	wantErr(t, "Get", err, mydb.ErrClosed)
	wantErr(t, "Set", s.Set("a", []byte("2")), mydb.ErrClosed)
	wantErr(t, "Delete", s.Delete("a"), mydb.ErrClosed)
}

// Edge case tests

func TestDeleteMissingKey(t *testing.T) {
	s := newStore(t, mydb.Config{})
	mustSet(t, s, "other", "1")

	wantErr(t, "Delete of a key never set", s.Delete("a"), mydb.ErrNotFound)

	mustSet(t, s, "a", "1")
	if err := s.Delete("a"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	wantErr(t, "second Delete", s.Delete("a"), mydb.ErrNotFound)

	wantValue(t, s, "other", "1")
}

func TestEmptyKey(t *testing.T) {
	s := newStore(t, mydb.Config{})
	mustSet(t, s, "other", "1")

	_, err := s.Get("")
	wantErr(t, "Get", err, mydb.ErrEmptyKey)
	wantErr(t, "Set", s.Set("", []byte("x")), mydb.ErrEmptyKey)
	wantErr(t, "Delete", s.Delete(""), mydb.ErrEmptyKey)

	wantValue(t, s, "other", "1")
}

func TestSetNilValue(t *testing.T) {
	s := newStore(t, mydb.Config{})
	mustSet(t, s, "existing", "1")

	wantErr(t, "Set on an existing key", s.Set("existing", nil), mydb.ErrNilValue)
	wantValue(t, s, "existing", "1")

	wantErr(t, "Set on a missing key", s.Set("missing", nil), mydb.ErrNilValue)
	wantMissing(t, s, "missing")
}

func TestSetEmptyValue(t *testing.T) {
	s := newStore(t, mydb.Config{})
	mustSet(t, s, "existing", "1")
	for _, key := range []string{"existing", "new"} {
		if err := s.Set(key, []byte{}); err != nil {
			t.Fatalf("Set(%q): %v", key, err)
		}
		wantValue(t, s, key, "")
	}
}

func TestGetEmptyValue(t *testing.T) {
	s := newStore(t, mydb.Config{})
	if err := s.Set("a", []byte{}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("a")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("Get = %#v, want an empty slice that is not nil", got)
	}
}

func TestSecondClose(t *testing.T) {
	s := newStore(t, mydb.Config{})
	if err := s.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	wantErr(t, "second Close", s.Close(), mydb.ErrClosed)
}

func TestFailedGetReturnsNil(t *testing.T) {
	open := newStore(t, mydb.Config{MaxKeyBytes: 4})
	closed := newStore(t, mydb.Config{})
	mustSet(t, closed, "a", "1")
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		store *mydb.Store
		key   string
		want  error
	}{
		{"missing key", open, "a", mydb.ErrNotFound},
		{"empty key", open, "", mydb.ErrEmptyKey},
		{"large key", open, "abcde", mydb.ErrKeyTooLarge},
		{"closed store", closed, "a", mydb.ErrClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.store.Get(tt.key)
			wantErr(t, "Get", err, tt.want)
			if got != nil {
				t.Fatalf("Get = %#v, want nil", got)
			}
		})
	}
}

func TestNegativeLimit(t *testing.T) {
	for _, cfg := range []mydb.Config{{MaxKeyBytes: -1}, {MaxValueBytes: -1}} {
		s, err := mydb.New(cfg)
		wantErr(t, "New", err, mydb.ErrInvalidConfig)
		if s != nil {
			t.Fatalf("New(%+v) returned a store, want nil", cfg)
		}
	}
}
