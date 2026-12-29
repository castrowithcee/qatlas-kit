package secretfill

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"
)

func TestGenerateFormats(t *testing.T) {
	generate := func(o Options) string {
		t.Helper()
		v, err := Generate(o)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := generate(Options{}); !regexp.MustCompile(`^[A-Za-z0-9]{32}$`).MatchString(v) {
		t.Errorf("default password %q", v)
	}
	for _, n := range []int{MinLength, 40, MaxLength} {
		if v := generate(Options{Length: n}); len(v) != n {
			t.Errorf("password of %d has %d", n, len(v))
		}
		if b, err := hex.DecodeString(generate(Options{Format: Hex, Length: n})); err != nil || len(b) != n {
			t.Errorf("hex of %d: %d bytes, %v", n, len(b), err)
		}
		if b, err := base64.StdEncoding.DecodeString(generate(Options{Format: Base64, Length: n})); err != nil || len(b) != n {
			t.Errorf("base64 of %d: %d bytes, %v", n, len(b), err)
		}
	}
	v4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	for range 100 {
		if v := generate(Options{Format: UUID}); !v4.MatchString(v) {
			t.Fatalf("uuid %q", v)
		}
	}
}

func TestGenerateAlphabet(t *testing.T) {
	for _, o := range []Options{{Length: MaxLength}, {Length: MaxLength, Symbols: true}} {
		alphabet := alphanumeric
		if o.Symbols {
			alphabet += symbols
		}
		if strings.ContainsAny(alphabet, "$#\"'`\\ ") {
			t.Fatalf("alphabet %q holds an excluded character", alphabet)
		}
		counts := map[rune]int{}
		const runs = 200
		for range runs {
			v, err := Generate(o)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range v {
				counts[r]++
			}
		}
		// About 3000 of each character; a bound of 20 % is more than ten standard deviations.
		mean := runs * MaxLength / len(alphabet)
		if len(counts) != len(alphabet) {
			t.Errorf("%d characters drawn, the alphabet has %d", len(counts), len(alphabet))
		}
		for _, r := range alphabet {
			if n := counts[r]; n < mean*8/10 || n > mean*12/10 {
				t.Errorf("%q drawn %d times, about %d expected", r, n, mean)
			}
		}
	}
}

func TestGenerateRefuses(t *testing.T) {
	for _, o := range []Options{
		{Format: UUID + 1}, {Length: MinLength - 1}, {Length: MaxLength + 1}, {Length: -1},
		{Format: Hex, Symbols: true}, {Format: UUID, Length: 16},
	} {
		if v, err := Generate(o); err == nil || v != "" {
			t.Errorf("%+v is taken", o)
		}
	}
}

func TestGenerateSourceError(t *testing.T) {
	broken := errors.New("broken source")
	old := random
	t.Cleanup(func() { random = old })
	random = iotest.ErrReader(broken)
	for f := Password; f <= UUID; f++ {
		if v, err := Generate(Options{Format: f}); !errors.Is(err, broken) || v != "" {
			t.Errorf("format %d: %q, %v", f, v, err)
		}
	}
	random = strings.NewReader("short")
	if v, err := Generate(Options{Format: Hex}); err == nil || v != "" {
		t.Errorf("a short source gives %q, %v", v, err)
	}
}
