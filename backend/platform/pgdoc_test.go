package platform

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"interim-registers/workforce"
)

type memDocs struct {
	body []byte
	rev  int64
}

func (m *memDocs) Load(context.Context, string) ([]byte, int64, bool, error) {
	if m.rev == 0 {
		return nil, 0, false, nil
	}
	return append([]byte(nil), m.body...), m.rev, true, nil
}

func (m *memDocs) Save(_ context.Context, _ string, body []byte, revision int64) (int64, error) {
	if revision != m.rev {
		return 0, ErrConflict
	}
	m.body = append([]byte(nil), body...)
	m.rev++
	if m.rev == 0 {
		m.rev = 1
	}
	return m.rev, nil
}

func TestPlatformDocumentFollowsTheDatabase(t *testing.T) {
	dir := t.TempDir()
	fs, err := OpenFileStore(dir, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.PutLocation(workforce.Location{ID: "l1", OrgID: "o1", Name: "Plant"}); err != nil {
		t.Fatal(err)
	}
	mem := &memDocs{}
	fs.docs = mem
	fs.mu.Lock()
	err = fs.persist()
	fs.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if mem.rev != 1 {
		t.Fatalf("revision %d", mem.rev)
	}
	next := &FileStore{path: filepath.Join(dir, "cache.json"), docs: mem}
	if err := next.syncFromDocs(); err != nil {
		t.Fatal(err)
	}
	if _, err := next.Location("o1", "l1"); err != nil {
		t.Fatal(err)
	}
	if next.storeMode() != "postgres" {
		t.Fatal(next.storeMode())
	}
	fs.rev = 0
	fs.mu.Lock()
	err = fs.persist()
	fs.mu.Unlock()
	if err == nil {
		t.Fatal("a stale revision was written over the database")
	}
}
