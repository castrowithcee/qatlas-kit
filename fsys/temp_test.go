package fsys

import (
	"errors"
	"strings"
	"testing"
)

func TestTempPrefix(t *testing.T) {
	for prefix, begin := range map[TempPrefix]string{"": ".tmp-", ".part-": ".part-", ".a b": ".a b"} {
		first, err := prefix.Name(true)
		second, _ := prefix.Name(true)
		if err != nil || !strings.HasPrefix(first, begin) || !strings.HasSuffix(first, ".tmp") || first == second ||
			len(first) <= len(begin)+len(".tmp") {
			t.Errorf("%q gives %q and %q, %v", prefix, first, second, err)
		}
	}
}

func TestTempPrefixRefused(t *testing.T) {
	for _, prefix := range []TempPrefix{"part-", "../", ".a/b", `.a\b`, ".a\x00", ".a\n", ".a\x7f", ".\u0085", ".\xff"} {
		for _, windows := range []bool{false, true} {
			if err := prefix.Check(windows); !errors.Is(err, ErrInvalid) {
				t.Errorf("%q, windows %v: %v", prefix, windows, err)
			}
		}
	}
	for _, prefix := range []TempPrefix{".a<", ".a>", ".a:", `.a"`, ".a|", ".a?", ".a*", TempPrefix("." + strings.Repeat("x", 300))} {
		if err := prefix.Check(true); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q on Windows: %v", prefix, err)
		}
	}
}
