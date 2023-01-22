package zerojson

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"math/rand"
	"path/filepath"
	"strconv"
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

		{" nul ", "1: n: nul", ErrIncompleteValue},
		{"t", "0: t: t", ErrIncompleteValue},
		{"\t\n fa", "3: f: fa", ErrIncompleteValue},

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
		{`"`, "0: \": \"", ErrIncompleteValue},
		{`"\"`, "0: \": \"\\\"", ErrIncompleteValue},
		{`"\a"`, "0: \": \"", ErrIncompleteValue},
		{`"\uabc"`, "0: \": \"\\uabc", ErrIncompleteHexEsc},
		{"\"\x00\"", "0: \": \"", ErrIncompleteValue},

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
		{"00", "0: 1: 0\n1: 1: 0\n", nil},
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
		{"-01", "0: 1: -0\n2: 1: 1", nil},
		{"1234567890", "0: 1: 1234567890", nil},
		{"-1234567890", "0: 1: -1234567890", nil},
		{"1.0123456789", "0: 1: 1.0123456789", nil},
		{"1.", "0: 1: 1.", ErrIncompleteValue},
		{"-", "0: 1: -", ErrIncompleteValue},
		{"-1e", "0: 1: -1e", ErrIncompleteValue},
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
		{` {"a" : 1,"b":true , "c" : "d" } `, `
1: {: {
2: ": "a"
8: 1: 1
10: ": "b"
14: t: true
21: ": "c"
27: ": "d"
31: }: }
`, nil},
		{`{"a": {"b": {"c": "d", "e": 1}, "f": null}}`, `
0: {: {
1: ": "a"
6: {: {
7: ": "b"
12: {: {
13: ": "c"
18: ": "d"
23: ": "e"
28: 1: 1
29: }: }
32: ": "f"
37: n: null
41: }: }
42: }: }
`, nil},

		{"[]", "0: [: [\n1: ]: ]", nil},
		{"[true]", "0: [: [\n1: t: true\n5: ]: ]", nil},
		{"[true,1 , false ]", `
0: [: [
1: t: true
6: 1: 1
10: f: false
16: ]: ]
`, nil},

		{`[1.02 , "a\b\"" , [ null, [] ], false]`, `
0: [: [
1: 1: 1.02
8: ": "a\b\""
18: [: [
20: n: null
26: [: [
27: ]: ]
29: ]: ]
32: f: false
37: ]: ]
`, nil},

		{`[{}]`, `
0: [: [
1: {: {
2: }: }
3: ]: ]
`, nil},
		{`[{},{}]`, `
0: [: [
1: {: {
2: }: }
4: {: {
5: }: }
6: ]: ]
`, nil},
		{`{"": []}`, `
0: {: {
1: ": ""
5: [: [
6: ]: ]
7: }: }
`, nil},

		{"{", "0: {: {\n1: \x00:", io.ErrUnexpectedEOF},
		{`{"x`, "0: {: {\n1: \": \"x", ErrIncompleteValue},
		{`{"x"`, "0: {: {\n1: \": \"x\"\n4: \x00:", io.ErrUnexpectedEOF},
		{`{"x":`, "0: {: {\n1: \": \"x\"\n5: \x00:", io.ErrUnexpectedEOF},
		{`{"x": 0`, "0: {: {\n1: \": \"x\"\n6: 1: 0\n7: \x00:", io.ErrUnexpectedEOF},
		{`{"x": 0,`, "0: {: {\n1: \": \"x\"\n6: 1: 0\n8: \x00:", io.ErrUnexpectedEOF},
		{`{"x",`, "0: {: {\n1: \": \"x\"\n4: ,: ,", ErrInvalidCodePoint},

		{"[", "0: [: [\n1: \x00:", io.ErrUnexpectedEOF},
		{`["x`, "0: [: [\n1: \": \"x", ErrIncompleteValue},
		{"[1", "0: [: [\n1: 1: 1\n2: \x00:", io.ErrUnexpectedEOF},
		{"[1,", "0: [: [\n1: 1: 1\n3: \x00:", io.ErrUnexpectedEOF},
		{"[1,[]", "0: [: [\n1: 1: 1\n3: [: [\n4: ]: ]\n5: \x00:", io.ErrUnexpectedEOF},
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
			require.Equal(t, strings.TrimSpace(c.out), strings.TrimSpace(buf.String()))

			if c.err != nil {
				require.Error(t, err)
				require.Equal(t, c.err, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestParser_Testdata(t *testing.T) {
	t.Skip()

	// parse each JSON document in testdata/ directory, make sure it parses
	// without error.
	files, err := ioutil.ReadDir("testdata")
	require.NoError(t, err)
	for _, file := range files {
		if ext := filepath.Ext(file.Name()); ext != ".json" {
			continue
		}

		t.Run(file.Name(), func(t *testing.T) {
			b, err := ioutil.ReadFile(filepath.Join("testdata", file.Name()))
			require.NoError(t, err)

			var buf bytes.Buffer
			p := parser{
				input: b,
				emit: func(offset int, typ byte, v []byte, err error) error {
					if err == io.EOF {
						return nil
					}

					if err != nil {
						return fmt.Errorf("%d: %c: %s: %v", offset, typ, string(v), err)
					}
					buf.Write(v)
					return nil
				},
			}

			// assert that zerojson parses without error
			err = p.parse()
			require.NoError(t, err)

			// assert correctness by parsing with encoding/json and then parsing the zerojson-emitted
			// document, and comparing the result.
			var m1, m2 map[string]interface{}
			require.NoError(t, json.Unmarshal(b, &m1))
			require.NoError(t, json.Unmarshal(buf.Bytes(), &m2))
			require.Equal(t, m1, m2)
		})
	}
}

func TestParser_Depth(t *testing.T) {
	depths := []int{1, 10, 100, 1_000, 10_000, 100_000, 1_000_000, 10_000_000}
	for _, depth := range depths {
		t.Run(strconv.Itoa(depth), func(t *testing.T) {
			var open, clos int

			p := parser{
				input: append(bytes.Repeat([]byte{'['}, depth), bytes.Repeat([]byte{']'}, depth)...),
				emit: func(offset int, typ byte, v []byte, err error) error {
					if err == io.EOF {
						return nil
					}

					switch typ {
					case '[':
						open++
					case ']':
						clos++
					default:
						t.Fatalf("unexpected JSON token type: %c", typ)
					}
					return err
				},
			}

			err := p.parse()
			require.NoError(t, err)
			require.Equal(t, depth, open)
			require.Equal(t, depth, clos)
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
