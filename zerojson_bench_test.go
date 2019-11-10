package zerojson

import (
	"io"
	"io/ioutil"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func BenchmarkTrue(b *testing.B) {
	benchmarkInput(b, " true ")
}

func BenchmarkFalse(b *testing.B) {
	benchmarkInput(b, " false ")
}

func BenchmarkNull(b *testing.B) {
	benchmarkInput(b, " null ")
}

func BenchmarkString(b *testing.B) {
	benchmarkInput(b, `"a\bcde\fghijklm\nopq\rs\t\uaB12vwxyz\"\\\/"`)
}

func BenchmarkNumber(b *testing.B) {
	benchmarkInput(b, `123.456e+7890`)
}

func BenchmarkSmallObject(b *testing.B) {
	benchmarkInput(b, `{"active": true, "name": "Foo Bar", "age": 42}`)
}

func BenchmarkSmallArray(b *testing.B) {
	benchmarkInput(b, `["a string", -10.234, false, null]`)
}

func BenchmarkDeeplyNested(b *testing.B) {
	benchmarkInput(b, strings.Repeat("[", 1_000_000)+strings.Repeat("]", 1_000_000))
}

func BenchmarkTestdata(b *testing.B) {
	files, err := ioutil.ReadDir("testdata")
	require.NoError(b, err)
	for _, file := range files {
		if ext := filepath.Ext(file.Name()); ext != ".json" {
			continue
		}

		b.Run(file.Name(), func(b *testing.B) {
			input, err := ioutil.ReadFile(filepath.Join("testdata", file.Name()))
			require.NoError(b, err)
			benchmarkInput(b, string(input))
		})
	}
}

func benchmarkInput(b *testing.B, input string) {
	p := parser{
		input: []byte(input),
		emit: func(offset int, typ byte, v []byte, err error) error {
			//fmt.Printf("[%c] %v\n", typ, string(v))
			if err == io.EOF {
				return nil
			}
			return err
		},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.stack = stack{}
		if err := p.parse(); err != nil {
			b.Fatal(err)
		}
	}
}
