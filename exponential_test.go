package backoff

import (
	"math"
	"testing"
	"time"
)

func TestBackOff(t *testing.T) {
	var (
		testInitialInterval     = 500 * time.Millisecond
		testRandomizationFactor = 0.1
		testMultiplier          = 2.0
		testMaxInterval         = 5 * time.Second
	)

	exp := NewExponentialBackOff()
	exp.InitialInterval = testInitialInterval
	exp.RandomizationFactor = testRandomizationFactor
	exp.Multiplier = testMultiplier
	exp.MaxInterval = testMaxInterval
	exp.Reset()

	var expectedResults = []time.Duration{500, 1000, 2000, 4000, 5000, 5000, 5000, 5000, 5000, 5000}
	for i, d := range expectedResults {
		expectedResults[i] = d * time.Millisecond
	}

	for _, expected := range expectedResults {
		assertEquals(t, expected, exp.currentInterval)
		// Assert that the next backoff falls in the expected range.
		var minInterval = expected - time.Duration(testRandomizationFactor*float64(expected))
		var maxInterval = expected + time.Duration(testRandomizationFactor*float64(expected))
		var actualInterval = exp.NextBackOff()
		if !(minInterval <= actualInterval && actualInterval <= maxInterval) {
			t.Error("error")
		}
	}
}

func TestBackOffCapsInitialInterval(t *testing.T) {
	for _, mode := range []string{"first use", "after reset"} {
		t.Run(mode, func(t *testing.T) {
			exp := NewExponentialBackOff()
			exp.MaxInterval = 20 * time.Millisecond
			exp.RandomizationFactor = 0

			if mode == "after reset" {
				exp.Reset()
			}
			assertEquals(t, exp.MaxInterval, exp.NextBackOff())
			assertEquals(t, exp.MaxInterval, exp.NextBackOff())
		})
	}
}

func TestGetRandomizedInterval(t *testing.T) {
	// 33% chance of being 1.
	assertEquals(t, 1, getRandomValueFromInterval(0.5, 0, 2))
	assertEquals(t, 1, getRandomValueFromInterval(0.5, 0.33, 2))
	// 33% chance of being 2.
	assertEquals(t, 2, getRandomValueFromInterval(0.5, 0.34, 2))
	assertEquals(t, 2, getRandomValueFromInterval(0.5, 0.66, 2))
	// 33% chance of being 3.
	assertEquals(t, 3, getRandomValueFromInterval(0.5, 0.67, 2))
	assertEquals(t, 3, getRandomValueFromInterval(0.5, 0.99, 2))
}

func TestBackOffOverflow(t *testing.T) {
	var (
		testInitialInterval time.Duration = math.MaxInt64 / 2
		testMaxInterval     time.Duration = math.MaxInt64
		testMultiplier                    = 2.1
	)

	exp := NewExponentialBackOff()
	exp.InitialInterval = testInitialInterval
	exp.Multiplier = testMultiplier
	exp.MaxInterval = testMaxInterval
	exp.Reset()

	exp.NextBackOff()
	// Assert that when an overflow is possible, the current interval time.Duration is set to the max interval time.Duration.
	assertEquals(t, testMaxInterval, exp.currentInterval)
}

func TestBackOffRandomizedOverflow(t *testing.T) {
	exp := NewExponentialBackOff()
	exp.InitialInterval = math.MaxInt64
	exp.MaxInterval = math.MaxInt64
	exp.RandomizationFactor = 0.5
	exp.Reset()

	for range 100 {
		if next := exp.NextBackOff(); next < 0 {
			t.Fatalf("NextBackOff() = %d, want non-negative", next)
		}
	}
}

func TestBackOffNeverNegative(t *testing.T) {
	// A randomization factor above 1 makes the low end of the interval
	// negative; the delay must clamp to zero instead of going negative
	// (a negative result could even collide with the Stop sentinel).
	assertEquals(t, 0, getRandomValueFromInterval(2, 0, 100))
	assertEquals(t, 0, getRandomValueFromInterval(0.5, 0, -100))
	assertEquals(t, 0, getRandomValueFromInterval(0, 0.5, -100))
	assertEquals(t, 0, getRandomValueFromInterval(math.NaN(), 0.5, 100))

	exp := NewExponentialBackOff()
	exp.InitialInterval = time.Second
	exp.RandomizationFactor = 2
	exp.Reset()
	for range 100 {
		if next := exp.NextBackOff(); next < 0 {
			t.Fatalf("NextBackOff() = %d, want non-negative", next)
		}
	}
}

func TestRandomizationFactorLimited(t *testing.T) {
	// A factor above 1 acts as 1: the range is [0, 2*interval], not a
	// wider range whose negative part clamps to zero.
	for _, r := range []float64{0, 0.25, 0.5, 0.75, 1} {
		assertEquals(t, getRandomValueFromInterval(1, r, 100), getRandomValueFromInterval(2, r, 100))
	}
	assertEquals(t, 100, getRandomValueFromInterval(5, 0.5, 100))

	// A negative factor disables jitter.
	assertEquals(t, 100, getRandomValueFromInterval(-0.5, 0, 100))
	assertEquals(t, 100, getRandomValueFromInterval(-0.5, 1, 100))
}

func TestMultiplierBelowOneKeepsIntervalConstant(t *testing.T) {
	for _, m := range []float64{1, 0.5, 0, -2, math.NaN()} {
		exp := NewExponentialBackOff()
		exp.InitialInterval = time.Second
		exp.RandomizationFactor = 0
		exp.Multiplier = m
		exp.Reset()
		for i := range 10 {
			if next := exp.NextBackOff(); next != time.Second {
				t.Fatalf("Multiplier=%v: NextBackOff() #%d = %v, want 1s", m, i+1, next)
			}
		}
	}
}

func assertEquals(t *testing.T, expected, value time.Duration) {
	if expected != value {
		t.Errorf("got: %d, expected: %d", value, expected)
	}
}

func TestBackOffNonPositiveMaxIntervalMeansNoCap(t *testing.T) {
	for _, maxInterval := range []time.Duration{0, -time.Second} {
		exp := NewExponentialBackOff()
		exp.InitialInterval = 500 * time.Millisecond
		exp.RandomizationFactor = 0
		exp.Multiplier = 2
		exp.MaxInterval = maxInterval
		exp.Reset()

		for _, expected := range []time.Duration{
			500 * time.Millisecond,
			time.Second,
			2 * time.Second,
			4 * time.Second,
		} {
			assertEquals(t, expected, exp.NextBackOff())
		}
	}
}

func TestBackOffNoCapDoesNotOverflow(t *testing.T) {
	exp := NewExponentialBackOff()
	exp.InitialInterval = math.MaxInt64 / 2
	exp.RandomizationFactor = 0
	exp.Multiplier = 2.1
	exp.MaxInterval = 0
	exp.Reset()

	assertEquals(t, math.MaxInt64/2, exp.NextBackOff())
	assertEquals(t, math.MaxInt64, exp.NextBackOff())
	assertEquals(t, math.MaxInt64, exp.NextBackOff())
}

func TestBackOffNonPositiveInitialIntervalUsesDefault(t *testing.T) {
	for _, initial := range []time.Duration{0, -time.Second} {
		exp := &ExponentialBackOff{InitialInterval: initial, Multiplier: 2, MaxInterval: time.Minute}
		for _, expected := range []time.Duration{
			DefaultInitialInterval,
			2 * DefaultInitialInterval,
			4 * DefaultInitialInterval,
		} {
			assertEquals(t, expected, exp.NextBackOff())
		}
	}
}

func TestBackOffTinyIntervalStillGrows(t *testing.T) {
	exp := NewExponentialBackOff()
	exp.InitialInterval = time.Nanosecond
	exp.RandomizationFactor = 0
	exp.Multiplier = DefaultMultiplier
	exp.MaxInterval = time.Second
	exp.Reset()

	// 1ns * 1.5 truncates back to 1ns, so without a minimum step the
	// interval would never grow toward MaxInterval.
	assertEquals(t, time.Nanosecond, exp.NextBackOff())
	assertEquals(t, 2*time.Nanosecond, exp.NextBackOff())
	assertEquals(t, 3*time.Nanosecond, exp.NextBackOff())

	var last time.Duration
	for range 100 {
		last = exp.NextBackOff()
	}
	if last <= 3*time.Nanosecond {
		t.Fatalf("interval stalled at %v, want growth toward %v", last, exp.MaxInterval)
	}
}
