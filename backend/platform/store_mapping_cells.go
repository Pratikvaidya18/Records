// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream U: staged mapping cells live beside the store, not in it.
//
// A staged client file (MappingSession) used to keep every cell in
// platform.json, so a 250-column, 100,000-row register added about 900 MB to
// the state file and every later write rewrote it. The cells (Raw, and Cells
// when they are not simply the data rows of Raw) are now written to
// DATA_DIR/mapping/<org>/<id>.cells.gz in a compact binary form, streamed,
// and read back only when one session is fetched. platform.json keeps the
// session's metadata. Sessions stored before this change still load with
// their inline cells. A sidecar is removed when its session is converted
// (cells cleared) or pruned as expired.

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

const mapCellsMagic = "RMC1"

func (f *FileStore) mapCellsPath(orgID, id string) (string, error) {
	if !validID(orgID) || !validID(id) {
		return "", fmt.Errorf("mapping cells: invalid id")
	}
	return filepath.Join(filepath.Dir(f.path), "mapping", orgID, id+".cells.gz"), nil
}

// mapCellsDerived reports whether cells are exactly the staged data rows
// of raw under the header row, so only raw needs storing.
func mapCellsDerived(raw, cells [][]mapCell, headerRow int, sheet string) bool {
	if len(raw) == 0 {
		return false
	}
	_, staged, e := mapStageRows(raw, headerRow-1, sheet, math.MaxInt) // checked at upload
	if e != nil || len(staged) != len(cells) {
		return false
	}
	for i := range staged {
		if len(staged[i]) != len(cells[i]) {
			return false
		}
		for j := range staged[i] {
			if staged[i][j] != cells[i][j] {
				return false
			}
		}
	}
	return true
}

func writeMapRows(w *bufio.Writer, rows [][]mapCell) error {
	var buf [binary.MaxVarintLen64]byte
	put := func(n int) error { _, err := w.Write(buf[:binary.PutUvarint(buf[:], uint64(n))]); return err }
	if err := put(len(rows)); err != nil {
		return err
	}
	for _, row := range rows {
		if err := put(len(row)); err != nil {
			return err
		}
		for _, c := range row {
			var fl byte
			if c.N {
				fl |= 1
			}
			if c.F {
				fl |= 2
			}
			if c.E {
				fl |= 4
			}
			if err := w.WriteByte(fl); err != nil {
				return err
			}
			if err := put(len(c.V)); err != nil {
				return err
			}
			if _, err := w.WriteString(c.V); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeMapCells writes raw and, unless derived, cells (tmp file, then rename).
func writeMapCells(path string, raw, cells [][]mapCell, derived bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("mapping cells dir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cells-*")
	if err != nil {
		return fmt.Errorf("mapping cells: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	zw, _ := gzip.NewWriterLevel(tmp, gzip.BestSpeed)
	bw := bufio.NewWriterSize(zw, 1<<20)
	if _, err := bw.WriteString(mapCellsMagic); err != nil {
		return err
	}
	flag := byte(0)
	if derived {
		flag = 1
	}
	if err := bw.WriteByte(flag); err != nil {
		return err
	}
	if err := writeMapRows(bw, raw); err != nil {
		return fmt.Errorf("mapping cells write: %w", err)
	}
	if !derived {
		if err := writeMapRows(bw, cells); err != nil {
			return fmt.Errorf("mapping cells write: %w", err)
		}
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	ok = true
	return nil
}

func readMapRows(r *bufio.Reader) ([][]mapCell, error) {
	n, err := binary.ReadUvarint(r)
	if err != nil {
		return nil, err
	}
	if n > 10_000_000 {
		return nil, errors.New("mapping cells: implausible row count")
	}
	rows := make([][]mapCell, 0, n)
	for i := uint64(0); i < n; i++ {
		m, err := binary.ReadUvarint(r)
		if err != nil || m > 1<<16 {
			return nil, errors.New("mapping cells: bad row")
		}
		// one string per row backs every value of the row
		cells := make([]mapCell, m)
		lens := make([]int, m)
		var arena []byte
		for j := range cells {
			fl, err := r.ReadByte()
			if err != nil {
				return nil, err
			}
			cells[j] = mapCell{N: fl&1 != 0, F: fl&2 != 0, E: fl&4 != 0}
			l, err := binary.ReadUvarint(r)
			if err != nil || l > xlsxMaxCellBytes {
				return nil, errors.New("mapping cells: bad cell")
			}
			start := len(arena)
			arena = append(arena, make([]byte, l)...)
			if _, err := io.ReadFull(r, arena[start:]); err != nil {
				return nil, err
			}
			lens[j] = int(l)
		}
		s, off := string(arena), 0
		for j := range cells {
			cells[j].V = s[off : off+lens[j]]
			off += lens[j]
		}
		rows = append(rows, cells)
	}
	return rows, nil
}

// readMapCells reads a sidecar; cells are re-staged from raw when derived.
func readMapCells(path string, headerRow int, sheet string) (raw, cells [][]mapCell, err error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer fh.Close()
	zr, err := gzip.NewReader(fh)
	if err != nil {
		return nil, nil, fmt.Errorf("mapping cells: %w", err)
	}
	defer zr.Close()
	br := bufio.NewReaderSize(zr, 1<<20)
	magic := make([]byte, len(mapCellsMagic)+1)
	if _, err := io.ReadFull(br, magic); err != nil || string(magic[:len(mapCellsMagic)]) != mapCellsMagic {
		return nil, nil, errors.New("mapping cells: not a cells file")
	}
	if raw, err = readMapRows(br); err != nil {
		return nil, nil, fmt.Errorf("mapping cells read: %w", err)
	}
	if magic[len(mapCellsMagic)] == 1 {
		_, cells, e := mapStageRows(raw, headerRow-1, sheet, math.MaxInt)
		if e != nil {
			return nil, nil, fmt.Errorf("mapping cells: re-stage: %s", e.Msg)
		}
		return raw, cells, nil
	}
	cells, err = readMapRows(br)
	if err != nil {
		return nil, nil, fmt.Errorf("mapping cells read: %w", err)
	}
	return raw, cells, nil
}

// putMapCellsSidecar moves a session's cells to its sidecar (or removes the
// sidecar when the session has none) and returns the session without them.
func (f *FileStore) putMapCellsSidecar(m MappingSession) (MappingSession, error) {
	p, err := f.mapCellsPath(m.OrgID, m.ID)
	if err != nil {
		return m, err
	}
	if len(m.Raw) == 0 && len(m.Cells) == 0 {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return m, fmt.Errorf("remove mapping cells: %w", err)
		}
		return m, nil
	}
	if err := writeMapCells(p, m.Raw, m.Cells, mapCellsDerived(m.Raw, m.Cells, m.HeaderRow, m.Sheet)); err != nil {
		return m, err
	}
	m.Raw, m.Cells = nil, nil
	return m, nil
}

// loadMapCellsSidecar fills a session's cells from its sidecar, if any.
func (f *FileStore) loadMapCellsSidecar(m MappingSession) (MappingSession, error) {
	if len(m.Raw) > 0 || len(m.Cells) > 0 {
		return m, nil // stored inline before sidecars
	}
	p, err := f.mapCellsPath(m.OrgID, m.ID)
	if err != nil {
		return m, err
	}
	raw, cells, err := readMapCells(p, m.HeaderRow, m.Sheet)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	m.Raw, m.Cells = raw, cells
	return m, nil
}

func (f *FileStore) removeMapCellsSidecar(orgID, id string) {
	if p, err := f.mapCellsPath(orgID, id); err == nil {
		_ = os.Remove(p)
	}
}
