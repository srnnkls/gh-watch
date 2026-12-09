package listen

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

func fakeStarter(output string, startErr error, gotArgs *[]string, stopped *bool) Starter {
	return func(_ context.Context, args []string) (io.Reader, func(), error) {
		if gotArgs != nil {
			*gotArgs = args
		}
		if startErr != nil {
			return nil, nil, startErr
		}
		return strings.NewReader(output), func() {
			if stopped != nil {
				*stopped = true
			}
		}, nil
	}
}

func received(wake <-chan struct{}, within time.Duration) bool {
	select {
	case <-wake:
		return true
	case <-time.After(within):
		return false
	}
}

func TestWakeSignalsOnEvents(t *testing.T) {
	var args []string
	var stopped bool
	wake, stop := Wake(context.Background(), "https://github.com/o/r/pull/1", PullRequestEvents,
		fakeStarter("{\"type\":\"a\"}\n\n{\"type\":\"b\"}\n", nil, &args, &stopped))

	if !received(wake, time.Second) {
		t.Fatal("expected a wake-up for the received events")
	}
	want := []string{"event", "listen", "--resource", "https://github.com/o/r/pull/1", "--follow", "--event"}
	if !slices.Equal(args[:len(want)], want) || !strings.Contains(args[len(want)], "check_suite.status.changed") {
		t.Errorf("unexpected args %v", args)
	}
	stop()
	if !stopped {
		t.Error("expected stop to end the listener")
	}
}

func TestWakeStaysQuietWhenUnavailable(t *testing.T) {
	tests := []struct {
		name    string
		starter Starter
	}{
		{"cannot start", fakeStarter("", errors.New("exec: gh not found"), nil, nil)},
		{"forbidden: exits without events", fakeStarter("", nil, nil, nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wake, stop := Wake(context.Background(), "https://github.com/o/r/pull/1", PullRequestEvents, tt.starter)
			defer stop()
			if received(wake, 50*time.Millisecond) {
				t.Error("expected no wake-up")
			}
		})
	}
}
