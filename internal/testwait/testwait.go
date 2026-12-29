// Package testwait is the one place tests take a deadline from. A loaded CI runner is slower than a workstation,
// so the CI scales every deadline with $TEST_TIME_SCALE instead of each test guessing its own margin.
package testwait

import (
	"os"
	"strconv"
	"testing"
	"time"
)

// ScaleEnv names the factor every deadline is multiplied with; unset or invalid means 1.
const ScaleEnv = "TEST_TIME_SCALE"

// Scaled returns d multiplied with the factor of ScaleEnv.
func Scaled(d time.Duration) time.Duration {
	f, err := strconv.ParseFloat(os.Getenv(ScaleEnv), 64)
	if err != nil || f < 1 {
		return d
	}
	return time.Duration(float64(d) * f)
}

// Until checks cond until it holds and fails the test when the scaled deadline d passes first.
func Until(t testing.TB, d time.Duration, what string, cond func() bool) {
	t.Helper()
	end := time.Now().Add(Scaled(d))
	for !cond() {
		if time.Now().After(end) {
			t.Fatalf("waited %v for %s", Scaled(d), what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
