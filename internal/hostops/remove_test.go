package hostops

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/docker/docker/errdefs"
)

func TestRemoveEachReportsHonestly(t *testing.T) {
	targets := []Container{{ID: "1", Name: "a"}, {ID: "2", Name: "b"}, {ID: "3", Name: "c"}}
	run := func(answers map[string]error) (Result, int) {
		calls := 0
		return removeEach(context.Background(), targets, func(_ context.Context, id string) error { calls++; return answers[id] }), calls
	}
	if r, n := run(nil); !r.OK || *r.ExitCode != 0 || n != 3 || r.Output != "Removed a\nRemoved b\nRemoved c" {
		t.Fatal(r, n)
	}
	// One that started again is refused by Docker; the rest are still clutter.
	if r, n := run(map[string]error{"2": errdefs.Conflict(errors.New("container is running"))}); r.OK || r.Unknown || *r.ExitCode != 1 || n != 3 || !strings.Contains(r.Output, "Not removed: b") {
		t.Fatal(r, n)
	}
	if r, n := run(map[string]error{"2": errors.New("connection reset")}); r.OK || !r.Unknown || r.ExitCode != nil || n != 2 {
		t.Fatal(r, n)
	}
}
