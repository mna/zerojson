package zerojson

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func BenchmarkZerojsonTrue(b *testing.B) {
	benchmarkInput(b, " true ")
}

func BenchmarkZerojsonFalse(b *testing.B) {
	benchmarkInput(b, " false ")
}

func BenchmarkZerojsonNull(b *testing.B) {
	benchmarkInput(b, " null ")
}

func BenchmarkZerojsonString(b *testing.B) {
	benchmarkInput(b, `"a\bcde\fghijklm\nopq\rs\t\uaB12vwxyz\"\\\/"`)
}

func BenchmarkZerojsonNumber(b *testing.B) {
	benchmarkInput(b, `123.456e+7890`)
}

func BenchmarkZerojsonSmallObject(b *testing.B) {
	benchmarkInput(b, `{"active": true, "name": "Foo Bar", "age": 42}`)
}

func BenchmarkZerojsonSmallArray(b *testing.B) {
	benchmarkInput(b, `["a string", -10.234, false, null]`)
}

func BenchmarkZerojsonDeeplyNested(b *testing.B) {
	benchmarkInput(b, strings.Repeat("[", 1_000_000)+strings.Repeat("]", 1_000_000))
}

func BenchmarkZerojsonTestdata(b *testing.B) {
	files, err := os.ReadDir("testdata")
	require.NoError(b, err)
	for _, file := range files {
		if ext := filepath.Ext(file.Name()); ext != ".json" {
			continue
		}

		b.Run(file.Name(), func(b *testing.B) {
			input, err := os.ReadFile(filepath.Join("testdata", file.Name()))
			require.NoError(b, err)
			benchmarkInput(b, string(input))
		})
	}
}

func benchmarkInput(b *testing.B, input string) {
	r := strings.NewReader(input)
	p := newParser(r)
	fn := func() error { return nil }
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		p.Reset(r)
		if err := p.Parse(fn); err != nil {
			b.Fatal(err)
		}
	}
}
