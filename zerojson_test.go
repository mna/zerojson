package zerojson

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParser(t *testing.T) {
	cases := []struct {
		in, out string
		err     error
	}{
		{"", "", nil},
		{" \t\n ", "", nil},

		{" nul ", "1: n: nul", ErrIncompleteToken},
		{"t", "0: t: t", ErrIncompleteToken},
		{"\t\n fa", "3: f: fa", ErrIncompleteToken},

		{"null", "0: n: null", nil},
		{"true", "0: t: true", nil},
		{"false", "0: f: false", nil},
		{" null", "1: n: null", nil},
		{"\ttrue", "1: t: true", nil},
		{"\n false", "2: f: false", nil},
		{" null ", "1: n: null", nil},
		{"\ttrue\t", "1: t: true", nil},
		{"\n false\n ", "2: f: false", nil},
		{"nulltruefalse", "0: n: null\n4: t: true\n8: f: false", nil},

		{`""`, `0: ": ""`, nil},
		{`"a"`, `0: ": "a"`, nil},
		{" \t\n" + `"" `, `3: ": ""`, nil},
		{`"a\bc\"\t\n\\\u0123"`, `0: ": "a\bc\"\t\n\\\u0123"`, nil},
		{`"\"`, "0: \": \"\\\"", ErrUnclosedString},
		{`"\a"`, "0: \": \"", ErrUnclosedString},
		{`"\uabc"`, "0: \": \"\\uabc", ErrIncompleteHexEsc},
		{"\"\x00\"", "0: \": \"", ErrUnclosedString},

		{"0", "0: 1: 0", nil},
		{"1", "0: 1: 1", nil},
		{"2", "0: 1: 2", nil},
		{"3", "0: 1: 3", nil},
		{"4", "0: 1: 4", nil},
		{"5", "0: 1: 5", nil},
		{"6", "0: 1: 6", nil},
		{"7", "0: 1: 7", nil},
		{"8", "0: 1: 8", nil},
		{"9", "0: 1: 9", nil},
		{"00", "0: 1: 0\n1: 1: 0\n", nil}, // TODO: would it be better to error?
		{"-0", "0: 1: -0", nil},
		{"-1", "0: 1: -1", nil},
		{"-2", "0: 1: -2", nil},
		{"-3", "0: 1: -3", nil},
		{"-4", "0: 1: -4", nil},
		{"-5", "0: 1: -5", nil},
		{"-6", "0: 1: -6", nil},
		{"-7", "0: 1: -7", nil},
		{"-8", "0: 1: -8", nil},
		{"-9", "0: 1: -9", nil},
		{"-01", "0: 1: -0\n2: 1: 1", nil}, // TODO: same
		{"1234567890", "0: 1: 1234567890", nil},
		{"-1234567890", "0: 1: -1234567890", nil},
		{"1.0123456789", "0: 1: 1.0123456789", nil},
		{"1.", "0: 1: 1.", ErrIncompleteNumber},
		{"-", "0: 1: -", ErrIncompleteNumber},
		{"0.123456789", "0: 1: 0.123456789", nil},
		{"-0.123456789", "0: 1: -0.123456789", nil},

		{"1.2e3", "0: 1: 1.2e3", nil},
		{"1.2E3", "0: 1: 1.2E3", nil},
		{"1.2e+3", "0: 1: 1.2e+3", nil},
		{"1.2E+3", "0: 1: 1.2E+3", nil},
		{"1.2e-3", "0: 1: 1.2e-3", nil},
		{"1.2E-3", "0: 1: 1.2E-3", nil},
		{"-1.2e+3", "0: 1: -1.2e+3", nil},
		{"-1.2E+3", "0: 1: -1.2E+3", nil},
		{"-1.2e-3", "0: 1: -1.2e-3", nil},
		{"-1.2E-3", "0: 1: -1.2E-3", nil},

		{"1e3", "0: 1: 1e3", nil},
		{"1E3", "0: 1: 1E3", nil},
		{"1e+3", "0: 1: 1e+3", nil},
		{"1E+3", "0: 1: 1E+3", nil},
		{"1e-3", "0: 1: 1e-3", nil},
		{"1E-3", "0: 1: 1E-3", nil},
		{"-1e+3", "0: 1: -1e+3", nil},
		{"-1E+3", "0: 1: -1E+3", nil},
		{"-1e-3", "0: 1: -1e-3", nil},
		{"-1E-3", "0: 1: -1E-3", nil},

		{"{}", "0: {: {\n1: }: }", nil},
		{`{"a" : 1}`, "0: {: {\n1: \": \"a\"\n7: 1: 1\n8: }: }", nil},
	}

	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			var buf bytes.Buffer

			p := parser{
				input: []byte(c.in),
				emit: func(offset int, typ byte, v []byte, err error) error {
					if err == io.EOF {
						return nil
					}
					fmt.Fprintf(&buf, "%d: %c: %s\n", offset, typ, string(v))
					return err
				},
			}
			err := p.parse()
			if c.err != nil {
				require.Error(t, err)
				require.Equal(t, c.err, err)
			} else {
				require.NoError(t, err)
			}

			require.Equal(t, strings.TrimSpace(c.out), strings.TrimSpace(buf.String()))
		})
	}
}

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
			b := s.peek()
			if b != v {
				t.Fatalf("peek: want %#U, got %#U", v, b)
			}
		}

		for i := len(vals) - 1; i >= 0; i-- {
			v := s.pop()
			if v != vals[i] {
				t.Fatalf("pop at %d: want %#U, got %#U", i, vals[i], v)
			}

			if i > 0 {
				want := vals[i-1]
				for j := 0; j < 2; j++ {
					got := s.peek()
					if want != got {
						t.Fatalf("peek at %d: want %#U, got %#U", i, want, got)
					}
				}
			}
		}
		if s.depth != 0 {
			t.Fatalf("depth should be 0, is %d", s.depth)
		}
		if got := s.peek(); got != 0 {
			t.Fatalf("peek when empty should be 0, got %#U", got)
		}
	}
}
