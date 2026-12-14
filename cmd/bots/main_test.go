package main

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestUnlimitedMeasurement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		time.AfterFunc(2500*time.Millisecond, cancel)
		var phases []string
		measure(ctx, start, 0, 0, 0, func(phase string) {
			phases = append(phases, phase)
		})
		if !slices.Equal(phases, []string{"measure", "measure", "measure"}) {
			t.Fatalf("unexpected phases %v", phases)
		}
		if elapsed := time.Since(start); elapsed != 2500*time.Millisecond {
			t.Fatalf("expected immediate stop on cancellation, elapsed %v", elapsed)
		}
	})
}

func TestTimedMeasurement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var phases []string
		measure(t.Context(), start, time.Second, time.Second, 1500*time.Millisecond, func(phase string) {
			phases = append(phases, phase)
		})
		if !slices.Equal(phases, []string{"ramp", "warmup", "measure", "measure"}) {
			t.Fatalf("unexpected phases %v", phases)
		}
		if elapsed := time.Since(start); elapsed != 3500*time.Millisecond {
			t.Fatalf("unexpected total duration %v", elapsed)
		}
	})
}
