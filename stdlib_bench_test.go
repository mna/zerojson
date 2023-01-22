package zerojson

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func BenchmarkStdlibUnmarshalTrue(b *testing.B) {
	benchmarkStdlibUnmarshalInput(b, " true ")
}

func BenchmarkStdlibDecoderTrue(b *testing.B) {
	benchmarkStdlibDecoderInput(b, " true ")
}

func BenchmarkStdlibUnmarshalFalse(b *testing.B) {
	benchmarkStdlibUnmarshalInput(b, " false ")
}

func BenchmarkStdlibDecoderFalse(b *testing.B) {
	benchmarkStdlibDecoderInput(b, " false ")
}

func BenchmarkStdlibUnmarshalNull(b *testing.B) {
	benchmarkStdlibUnmarshalInput(b, " null ")
}

func BenchmarkStdlibDecoderNull(b *testing.B) {
	benchmarkStdlibDecoderInput(b, " null ")
}

func BenchmarkStdlibUnmarshalString(b *testing.B) {
	benchmarkStdlibUnmarshalInput(b, `"a\bcde\fghijklm\nopq\rs\t\uaB12vwxyz\"\\\/"`)
}

func BenchmarkStdlibDecoderString(b *testing.B) {
	benchmarkStdlibDecoderInput(b, `"a\bcde\fghijklm\nopq\rs\t\uaB12vwxyz\"\\\/"`)
}

func BenchmarkStdlibUnmarshalNumber(b *testing.B) {
	benchmarkStdlibUnmarshalInput(b, `123.456e+7890`)
}

func BenchmarkStdlibDecoderNumber(b *testing.B) {
	benchmarkStdlibDecoderInput(b, `123.456e+7890`)
}

func BenchmarkStdlibUnmarshalSmallObject(b *testing.B) {
	benchmarkStdlibUnmarshalInput(b, `{"active": true, "name": "Foo Bar", "age": 42}`)
}

func BenchmarkStdlibDecoderSmallObject(b *testing.B) {
	benchmarkStdlibDecoderInput(b, `{"active": true, "name": "Foo Bar", "age": 42}`)
}

func BenchmarkStdlibUnmarshalSmallArray(b *testing.B) {
	benchmarkStdlibUnmarshalInput(b, `["a string", -10.234, false, null]`)
}

func BenchmarkStdlibDecoderSmallArray(b *testing.B) {
	benchmarkStdlibDecoderInput(b, `["a string", -10.234, false, null]`)
}

func BenchmarkStdlibUnmarshalDeeplyNested(b *testing.B) {
	benchmarkStdlibUnmarshalInput(b, strings.Repeat("[", 1_000_000)+strings.Repeat("]", 1_000_000))
}

func BenchmarkStdlibUnmarshalTestdata(b *testing.B) {
	files, err := os.ReadDir("testdata")
	require.NoError(b, err)
	for _, file := range files {
		if ext := filepath.Ext(file.Name()); ext != ".json" {
			continue
		}

		b.Run(file.Name(), func(b *testing.B) {
			input, err := os.ReadFile(filepath.Join("testdata", file.Name()))
			require.NoError(b, err)
			benchmarkStdlibUnmarshalInput(b, string(input))
		})
	}
}

func benchmarkStdlibUnmarshalInput(b *testing.B, input string) {
	data := []byte(input)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		var raw json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			b.Fatal(err)
		}
	}
}

var Tok json.Token

func benchmarkStdlibDecoderInput(b *testing.B, input string) {
	r := strings.NewReader(input)
	dec := json.NewDecoder(r)
	dec.UseNumber()
	b.ResetTimer()

	var err error
	for i := 0; i < b.N; i++ {
		r.Reset(input)
		for {
			Tok, err = dec.Token()
			if err != nil {
				if err == io.EOF {
					break
				}
				b.Fatal(err)
			}
			//fmt.Printf("[%T] %[1]v\n", tok)
		}
	}
}
