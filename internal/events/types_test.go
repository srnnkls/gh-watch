package events

import "testing"

func TestExitCode(t *testing.T) {
	tests := []struct {
		event EventType
		want  int
	}{
		{CIFailed, 1},
		{PRClosed, 1},
		{CISuperseded, 4},
		{CIAllPassed, 0},
		{PRMerged, 0},
		{CommentAdded, 0},
	}
	for _, tt := range tests {
		if got := ExitCode(Event{Event: tt.event}); got != tt.want {
			t.Errorf("ExitCode(%s) = %d, want %d", tt.event, got, tt.want)
		}
	}
}
