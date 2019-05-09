package zerojson

import (
	"math/rand"
	"testing"
	"time"
)

func TestStack(t *testing.T) {
	seed := time.Now().UnixNano()
	rnd := rand.New(rand.NewSource(seed))

	// make sure to bleed into dynamic allocation
	max := staticStackSize*64 + rnd.Intn(1000) + 1

	// generate the slice of values to push and pop
	vals := make([]byte, max)
	for i := range vals {
		if rnd.Intn(2) == 1 {
			vals[i] = '{'
		} else {
			vals[i] = '['
		}
	}
	t.Logf("seed=%d\nmax=%d\nvalues=%s", seed, max, string(vals))

	var s stack

	// repeat a couple times, so we push after pop
	for count := 0; count < 2; count++ {
		for _, v := range vals {
			s.push(v)
		}

		for i := len(vals) - 1; i >= 0; i-- {
			v := s.pop()
			if v != vals[i] {
				t.Fatalf("at %d: want %x, got %x", i, vals[i], v)
			}
		}
		if s.depth != 0 {
			t.Fatalf("depth should be 0, is %d", s.depth)
		}
	}
}
