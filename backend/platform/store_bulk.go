// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream U: all-or-nothing batches for bulk imports.
//
// A bulk commit saves every row through the owning workstream's own
// repository methods (PutUser, PutContract, PutComponentClass, ...), so the
// store rules stay theirs. Batch runs those calls against a shadow FileStore
// that shares the live state's maps but never persists; the live store's
// write lock is held for the whole batch, so no other request reads a half
// applied file. The state is written to disk once at the end. If any call
// fails, or the single write fails, every change is undone in reverse order
// and nothing is saved.

type fileTx struct {
	undos []func()
}

// bulkBatcher is implemented by stores that can apply many writes atomically.
type bulkBatcher interface {
	Batch(fn func(tx Repository) error) error
}

// Batch applies fn's writes atomically (see the file comment). fn must use
// only tx: the live store is locked while it runs.
func (f *FileStore) Batch(fn func(tx Repository) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	saved := f.st
	shadow := &FileStore{path: f.path, st: f.st, clock: f.clock, tx: &fileTx{}}
	undo := func() {
		for i := len(shadow.tx.undos) - 1; i >= 0; i-- {
			if u := shadow.tx.undos[i]; u != nil {
				u()
			}
		}
		f.st = saved
	}
	if err := fn(shadow); err != nil {
		undo()
		return err
	}
	f.st = shadow.st
	if err := f.persist(); err != nil {
		undo()
		return err
	}
	return nil
}
