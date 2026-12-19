package api

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/daniel-ferrer/atlas/internal/hostops"
)

func leftoverFixture(t *testing.T) (*server, *fakeOps) {
	s, f := fixture(t)
	old := time.Now().Add(-8 * 24 * time.Hour)
	f.many = map[string]hostops.Container{
		"old_a": {ID: "id-a", Name: "old_a", State: "exited", ExitCode: 255, FinishedAt: old},
		"old_b": {ID: "id-b", Name: "old_b", State: "dead", ExitCode: 1, FinishedAt: old},
	}
	return s, f
}
func TestRemoveContainersActsOnIDs(t *testing.T) {
	s, f := leftoverFixture(t)
	if w := request(s, body("remove-containers")); w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatal(w.Code, w.Body)
	}
	if !slices.Equal(f.removed, []string{"id-a", "id-b"}) {
		t.Fatal(f.removed)
	}
}
func TestRemoveContainersIsAllOrNothing(t *testing.T) {
	for name, alter := range map[string]func(*hostops.Container){
		"running":           func(c *hostops.Container) { c.State = "running" },
		"created":           func(c *hostops.Container) { c.State = "created" },
		"stopped cleanly":   func(c *hostops.Container) { c.ExitCode = 0 },
		"stopped this week": func(c *hostops.Container) { c.FinishedAt = time.Now().Add(-6 * 24 * time.Hour) },
		"unknown stop time": func(c *hostops.Container) { c.FinishedAt = time.Time{} },
		"renamed":           func(c *hostops.Container) { c.Name = "other" },
		"no id":             func(c *hostops.Container) { c.ID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			s, f := leftoverFixture(t)
			c := f.many["old_b"]
			alter(&c)
			f.many["old_b"] = c
			if w := request(s, body("remove-containers")); w.Code != 422 {
				t.Fatal(w.Code, w.Body)
			}
			nothingRan(t, f)
		})
	}
	t.Run("disabled", func(t *testing.T) {
		s, f := leftoverFixture(t)
		s.cfg.Actions = []string{"restart-container"}
		if w := request(s, body("remove-containers")); w.Code != 422 {
			t.Fatal(w.Code)
		}
		nothingRan(t, f)
	})
}
func TestRemoveContainersRefusesBadLists(t *testing.T) {
	many := make([]string, 51)
	for i := range many {
		many[i] = fmt.Sprintf("%q", fmt.Sprint("c", i))
	}
	for _, names := range []string{`[]`, `null`, `"old_a"`, `[null]`, `["old_a","old_a"]`, `["-f"]`, `["a b"]`, `["old_a;id"]`, `["../x"]`, `["atlas"]`, "[" + strings.Join(many, ",") + "]"} {
		s, f := leftoverFixture(t)
		w := request(s, strings.Replace(body("remove-containers"), `["old_a","old_b"]`, names, 1))
		if w.Code != 400 && w.Code != 422 {
			t.Fatal(names, w.Code)
		}
		nothingRan(t, f)
	}
	for _, command := range []string{"docker rm -f old_a old_b", "docker rm -v old_a old_b", "docker rm old_a", "docker rm old_b old_a"} {
		s, f := leftoverFixture(t)
		if w := request(s, strings.Replace(body("remove-containers"), "docker rm old_a old_b", command, 1)); w.Code != 409 {
			t.Fatal(command, w.Code)
		}
		nothingRan(t, f)
	}
}
func TestActionKindsAreReported(t *testing.T) {
	s, _ := fixture(t)
	get := func(token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/actions", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, r)
		return w
	}
	if w := get("wrong"); w.Code != 401 && w.Code != 403 {
		t.Fatal(w.Code)
	}
	s.cfg.Actions = []string{"remove-containers"}
	if w := get(s.cfg.Token); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"kinds":["remove-containers"]}` {
		t.Fatal(w.Code, w.Body)
	}
	s.cfg.Actions = nil
	if w := get(s.cfg.Token); strings.TrimSpace(w.Body.String()) != `{"kinds":[]}` {
		t.Fatal(w.Body)
	}
}
