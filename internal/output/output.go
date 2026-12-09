// Package output writes watch events as JSON lines.
package output

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/justincampbell/gh-watch/internal/events"
)

// Writer writes JSON events to stdout.
type Writer struct {
	JSON io.Writer
}

// WriteEvents writes each event as one JSON line, stopping at the first event that fails to encode.
func (w *Writer) WriteEvents(evts []events.Event) {
	for _, e := range evts {
		data, err := json.Marshal(e)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintln(w.JSON, string(data))
	}
}
