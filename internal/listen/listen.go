// Package listen turns GitHub event streams (gh event listen) into wake-up signals for the poller.
package listen

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/cli/go-gh/v2"
)

// PullRequestEvents are the event types gh event listen offers for pull requests.
var PullRequestEvents = []string{
	"com.github.pull_request.review.submitted.v1",
	"com.github.pull_request.state.changed.v1",
	"com.github.pull_request.head.changed.v1",
	"com.github.pull_request.merge_conflict.v1",
	"com.github.pull_request.check_suite.status.changed.v1",
}

// Starter starts a listener process with args and returns its stdout and a function that stops and reaps it.
type Starter func(ctx context.Context, args []string) (stdout io.Reader, stop func(), err error)

// Wake signals once per event received for resource, stays quiet when listening is unavailable, and returns a stop function.
func Wake(ctx context.Context, resource string, events []string, start Starter) (signals <-chan struct{}, stop func()) {
	args := []string{"event", "listen", "--resource", resource, "--follow", "--event", strings.Join(events, ",")}
	stdout, stop, err := start(ctx, args)
	if err != nil {
		return nil, func() {}
	}
	wake := make(chan struct{}, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) == "" {
				continue
			}
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	}()
	return wake, stop
}

// GH starts gh itself, discarding its status messages on stderr.
func GH(ctx context.Context, args []string) (io.Reader, func(), error) {
	path, err := gh.Path()
	if err != nil {
		return nil, nil, fmt.Errorf("locating gh: %w", err)
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // runs the gh binary gh itself resolved, with arguments built by this package
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("piping gh output: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("starting gh: %w", err)
	}
	stop := func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
	return stdout, stop, nil
}
