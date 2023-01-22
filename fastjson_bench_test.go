package zerojson

import (
	"io/ioutil"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/valyala/fastjson"
)

func BenchmarkFastjsonTrue(b *testing.B) {
	benchmarkFastjsonInput(b, " true ")
}

func BenchmarkFastjsonFalse(b *testing.B) {
	benchmarkFastjsonInput(b, " false ")
}

func BenchmarkFastjsonNull(b *testing.B) {
	benchmarkFastjsonInput(b, " null ")
}

func BenchmarkFastjsonString(b *testing.B) {
	benchmarkFastjsonInput(b, `"a\bcde\fghijklm\nopq\rs\t\uaB12vwxyz\"\\\/"`)
}

func BenchmarkFastjsonNumber(b *testing.B) {
	benchmarkFastjsonInput(b, `123.456e+7890`)
}

func BenchmarkFastjsonSmallObject(b *testing.B) {
	benchmarkFastjsonInput(b, `{"active": true, "name": "Foo Bar", "age": 42}`)
}

func BenchmarkFastjsonSmallArray(b *testing.B) {
	benchmarkFastjsonInput(b, `["a string", -10.234, false, null]`)
}

func BenchmarkFastjsonDeeplyNested(b *testing.B) {
	benchmarkFastjsonInput(b, strings.Repeat("[", 1_000_000)+strings.Repeat("]", 1_000_000))
}

func BenchmarkFastjsonTestdata(b *testing.B) {
	files, err := ioutil.ReadDir("testdata")
	require.NoError(b, err)
	for _, file := range files {
		if ext := filepath.Ext(file.Name()); ext != ".json" {
			continue
		}

		b.Run(file.Name(), func(b *testing.B) {
			input, err := ioutil.ReadFile(filepath.Join("testdata", file.Name()))
			require.NoError(b, err)
			benchmarkFastjsonInput(b, string(input))
		})
	}
}

func benchmarkFastjsonInput(b *testing.B, input string) {
	//var p fastjson.Parser
	for i := 0; i < b.N; i++ {
		// NOTE: p.Parse does not fully validate the JSON, see https://github.com/valyala/fastjson/issues/88
		//if _, err := p.Parse(input); err != nil {
		if err := fastjson.Validate(input); err != nil {
			b.Fatal(err)
		}
	}
}
