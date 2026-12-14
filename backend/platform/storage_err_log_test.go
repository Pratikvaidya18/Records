package platform

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"testing"
)

type failArts struct{ err error }

func (f failArts) Put(string, string, []byte) (string, error) { return "", f.err }
func (f failArts) Get(string, string) ([]byte, error)         { return nil, f.err }
func (f failArts) Remove(string, string) error                { return f.err }
func (f failArts) RemoveAll(string, string) error             { return f.err }

// A storage failure must keep the generic client body and write the real
// cause, the request method and path, and the org id to the server log.
func TestRepoErrLogsCauseAndKeepsGenericBody(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	id := returnItem(t, admin, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
	cause := errors.New("synthetic-disk-full")
	e.srv.arts = failArts{err: fmt.Errorf("artifact put: %w", cause)}

	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	r := admin.do("POST", "/returns/"+id+"/generate", map[string]any{})
	if r.Status != 500 {
		t.Fatalf("generate: %d %s", r.Status, r.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(r.Body, &body); err != nil {
		t.Fatalf("body: %s", r.Body)
	}
	if body["code"] != "storage" || body["error"] != "storage error" || len(body) != 2 {
		t.Fatalf("client body changed: %s", r.Body)
	}
	if strings.Contains(string(r.Body), "synthetic-disk-full") || strings.Contains(string(r.Body), "artifact put") {
		t.Fatalf("cause leaked to the client: %s", r.Body)
	}

	logged := buf.String()
	t.Logf("log line: %s", strings.TrimSpace(logged))
	for _, want := range []string{
		"platform:",
		"storage on POST",
		"/returns/" + id + "/generate",
		"org " + admin.org,
		"artifact put: synthetic-disk-full",
		"cause chain:",
		"synthetic-disk-full",
	} {
		if !strings.Contains(logged, want) {
			t.Errorf("log missing %q\nlog: %s", want, logged)
		}
	}
}
