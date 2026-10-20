// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package pdfdoc is a minimal PDF object reader and writer for the documents
// Records itself produces: Chromium print output and Records' own incremental
// updates, which use classic cross-reference tables and no object streams.
// It reads objects, walks the page tree, extracts pages into a new file and
// appends incremental updates (used by the PAdES signer). Files that use
// cross-reference streams are refused with ErrUnsupported rather than guessed.
package pdfdoc

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strconv"
)

// ErrUnsupported marks PDF features this reader deliberately does not handle.
var ErrUnsupported = errors.New("pdfdoc: unsupported PDF structure")

// Value is one PDF object: Name, Number, String, HexString, Bool, Null, Ref,
// Array, Dict or *Stream.
type Value any

type (
	// Name is a PDF name without the leading slash.
	Name string
	// Number keeps the token as written so values round-trip exactly.
	Number string
	// String is a literal string's decoded bytes.
	String []byte
	// HexString is a hexadecimal string's decoded bytes.
	HexString []byte
	// Bool is true or false.
	Bool bool
	// Null is the null object.
	Null struct{}
	// Array is a PDF array.
	Array []Value
	// Dict is a PDF dictionary; keys are names without the slash.
	Dict map[string]Value
)

// Ref is an indirect reference.
type Ref struct{ Num, Gen int }

// Stream is a stream object with its raw (still encoded) data.
type Stream struct {
	Dict Dict
	Data []byte
}

// Int parses a Number as an integer.
func (n Number) Int() (int64, error) { return strconv.ParseInt(string(n), 10, 64) }

// Float parses a Number.
func (n Number) Float() (float64, error) { return strconv.ParseFloat(string(n), 64) }

// Doc is a parsed file.
type Doc struct {
	b         []byte
	offsets   map[int]int64
	cache     map[int]Value
	Trailer   Dict
	StartXref int64
	Size      int
}

// Parse reads the cross-reference chain of b.
func Parse(b []byte) (*Doc, error) {
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		return nil, fmt.Errorf("pdfdoc: not a PDF")
	}
	tail := b[max(0, len(b)-1024):]
	i := bytes.LastIndex(tail, []byte("startxref"))
	if i < 0 {
		return nil, fmt.Errorf("pdfdoc: no startxref")
	}
	lx := &lexer{b: tail, pos: i + len("startxref")}
	v, err := lx.value()
	if err != nil {
		return nil, fmt.Errorf("pdfdoc: startxref: %w", err)
	}
	n, ok := v.(Number)
	if !ok {
		return nil, fmt.Errorf("pdfdoc: bad startxref")
	}
	start, err := n.Int()
	if err != nil || start <= 0 || start >= int64(len(b)) {
		return nil, fmt.Errorf("pdfdoc: startxref out of range")
	}
	d := &Doc{b: b, offsets: map[int]int64{}, cache: map[int]Value{}, StartXref: start}
	seen := map[int64]bool{}
	for off := start; off > 0; {
		if seen[off] {
			return nil, fmt.Errorf("pdfdoc: cross-reference loop")
		}
		seen[off] = true
		tr, err := d.readXref(off)
		if err != nil {
			return nil, err
		}
		if d.Trailer == nil {
			d.Trailer = tr
		}
		off = 0
		if p, ok := tr["Prev"].(Number); ok {
			if off, err = p.Int(); err != nil {
				return nil, fmt.Errorf("pdfdoc: bad /Prev")
			}
		}
	}
	sz, _ := d.Trailer["Size"].(Number)
	s, err := sz.Int()
	if err != nil || s <= 0 {
		return nil, fmt.Errorf("pdfdoc: trailer has no /Size")
	}
	d.Size = int(s)
	return d, nil
}

// Bytes returns the file the document was parsed from.
func (d *Doc) Bytes() []byte { return d.b }

func (d *Doc) readXref(off int64) (Dict, error) {
	lx := &lexer{b: d.b, pos: int(off)}
	lx.skip()
	if !bytes.HasPrefix(d.b[lx.pos:], []byte("xref")) {
		return nil, fmt.Errorf("%w: cross-reference streams", ErrUnsupported)
	}
	lx.pos += 4
	for {
		lx.skip()
		if bytes.HasPrefix(d.b[lx.pos:], []byte("trailer")) {
			lx.pos += len("trailer")
			v, err := lx.value()
			if err != nil {
				return nil, fmt.Errorf("pdfdoc: trailer: %w", err)
			}
			tr, ok := v.(Dict)
			if !ok {
				return nil, fmt.Errorf("pdfdoc: trailer is not a dictionary")
			}
			if _, ok := tr["XRefStm"]; ok {
				return nil, fmt.Errorf("%w: hybrid cross-reference", ErrUnsupported)
			}
			return tr, nil
		}
		first, err := lx.int()
		if err != nil {
			return nil, fmt.Errorf("pdfdoc: xref subsection: %w", err)
		}
		count, err := lx.int()
		if err != nil || count < 0 || count > 10_000_000 {
			return nil, fmt.Errorf("pdfdoc: xref subsection count")
		}
		for k := 0; k < count; k++ {
			o, err1 := lx.int()
			_, err2 := lx.int()
			lx.skip()
			if err1 != nil || err2 != nil || lx.pos >= len(d.b) {
				return nil, fmt.Errorf("pdfdoc: xref entry")
			}
			kind := d.b[lx.pos]
			lx.pos++
			num := first + k
			if _, have := d.offsets[num]; have {
				continue // a newer section already set it
			}
			switch kind {
			case 'n':
				d.offsets[num] = int64(o)
			case 'f':
				d.offsets[num] = -1
			default:
				return nil, fmt.Errorf("pdfdoc: xref entry type %q", kind)
			}
		}
	}
}

// Object returns object num (Null when free or absent).
func (d *Doc) Object(num int) (Value, error) {
	if v, ok := d.cache[num]; ok {
		return v, nil
	}
	off, ok := d.offsets[num]
	if !ok || off < 0 {
		return Null{}, nil
	}
	if off >= int64(len(d.b)) {
		return nil, fmt.Errorf("pdfdoc: object %d offset out of range", num)
	}
	lx := &lexer{b: d.b, pos: int(off), resolveLen: d.lengthOf}
	n, err := lx.int()
	if err != nil || n != num {
		return nil, fmt.Errorf("pdfdoc: object %d not at its offset", num)
	}
	if _, err := lx.int(); err != nil {
		return nil, fmt.Errorf("pdfdoc: object %d generation", num)
	}
	if !lx.keyword("obj") {
		return nil, fmt.Errorf("pdfdoc: object %d: missing obj", num)
	}
	v, err := lx.value()
	if err != nil {
		return nil, fmt.Errorf("pdfdoc: object %d: %w", num, err)
	}
	if dict, ok := v.(Dict); ok && lx.keyword("stream") {
		s, err := lx.stream(dict)
		if err != nil {
			return nil, fmt.Errorf("pdfdoc: object %d: %w", num, err)
		}
		if t, _ := dict["Type"].(Name); t == "ObjStm" || t == "XRef" {
			return nil, fmt.Errorf("%w: object streams", ErrUnsupported)
		}
		v = s
	}
	d.cache[num] = v
	return v, nil
}

func (d *Doc) lengthOf(v Value) (int, error) {
	if r, ok := v.(Ref); ok {
		x, err := d.Object(r.Num)
		if err != nil {
			return 0, err
		}
		v = x
	}
	n, ok := v.(Number)
	if !ok {
		return 0, fmt.Errorf("stream /Length is not a number")
	}
	i, err := n.Int()
	return int(i), err
}

// Resolve follows a reference (one level; references never point to references in practice).
func (d *Doc) Resolve(v Value) (Value, error) {
	for i := 0; i < 8; i++ {
		r, ok := v.(Ref)
		if !ok {
			return v, nil
		}
		x, err := d.Object(r.Num)
		if err != nil {
			return nil, err
		}
		v = x
	}
	return nil, fmt.Errorf("pdfdoc: reference chain too long")
}

// DictOf resolves v to a dictionary (a stream's dictionary counts).
func (d *Doc) DictOf(v Value) (Dict, error) {
	x, err := d.Resolve(v)
	if err != nil {
		return nil, err
	}
	switch t := x.(type) {
	case Dict:
		return t, nil
	case *Stream:
		return t.Dict, nil
	}
	return nil, fmt.Errorf("pdfdoc: expected a dictionary, got %T", x)
}

// RootRef is the catalogue reference.
func (d *Doc) RootRef() (Ref, error) {
	r, ok := d.Trailer["Root"].(Ref)
	if !ok {
		return Ref{}, fmt.Errorf("pdfdoc: trailer has no /Root")
	}
	return r, nil
}

// PageRefs lists the page objects in page order.
func (d *Doc) PageRefs() ([]Ref, error) {
	rr, err := d.RootRef()
	if err != nil {
		return nil, err
	}
	cat, err := d.DictOf(rr)
	if err != nil {
		return nil, err
	}
	var out []Ref
	seen := map[int]bool{}
	var walk func(v Value, depth int) error
	walk = func(v Value, depth int) error {
		r, ok := v.(Ref)
		if !ok || depth > 64 || seen[r.Num] {
			return fmt.Errorf("pdfdoc: malformed page tree")
		}
		seen[r.Num] = true
		node, err := d.DictOf(r)
		if err != nil {
			return err
		}
		if t, _ := node["Type"].(Name); t == "Page" {
			out = append(out, r)
			return nil
		}
		kids, err := d.Resolve(node["Kids"])
		if err != nil {
			return err
		}
		arr, _ := kids.(Array)
		for _, k := range arr {
			if err := walk(k, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(cat["Pages"], 0); err != nil {
		return nil, err
	}
	return out, nil
}

// inheritable page attributes (ISO 32000-1, 7.7.3.4).
var inheritable = []string{"Resources", "MediaBox", "CropBox", "Rotate"}

// PageDict returns a page's dictionary with inherited attributes filled in.
func (d *Doc) PageDict(r Ref) (Dict, error) {
	pd, err := d.DictOf(r)
	if err != nil {
		return nil, err
	}
	out := Dict{}
	for k, v := range pd {
		out[k] = v
	}
	parent := pd["Parent"]
	for depth := 0; parent != nil && depth < 64; depth++ {
		node, err := d.DictOf(parent)
		if err != nil {
			break
		}
		for _, k := range inheritable {
			if _, ok := out[k]; !ok {
				if v, ok := node[k]; ok {
					out[k] = v
				}
			}
		}
		parent = node["Parent"]
	}
	return out, nil
}

// MediaBox returns a page's width and height in points.
func (d *Doc) MediaBox(r Ref) (float64, float64, error) {
	pd, err := d.PageDict(r)
	if err != nil {
		return 0, 0, err
	}
	v, err := d.Resolve(pd["MediaBox"])
	if err != nil {
		return 0, 0, err
	}
	arr, _ := v.(Array)
	if len(arr) != 4 {
		return 0, 0, fmt.Errorf("pdfdoc: page has no MediaBox")
	}
	var f [4]float64
	for i, x := range arr {
		n, ok := x.(Number)
		if !ok {
			return 0, 0, fmt.Errorf("pdfdoc: bad MediaBox")
		}
		if f[i], err = n.Float(); err != nil {
			return 0, 0, err
		}
	}
	return f[2] - f[0], f[3] - f[1], nil
}

// ---------- writing ----------

// Serialize writes v in PDF syntax. Dictionary keys are sorted so output is
// deterministic.
func Serialize(w *bytes.Buffer, v Value) {
	switch t := v.(type) {
	case nil, Null:
		w.WriteString("null")
	case Name:
		w.WriteByte('/')
		for _, c := range []byte(t) {
			if c < 0x21 || c > 0x7e || bytes.IndexByte([]byte("#()<>[]{}/%"), c) >= 0 {
				fmt.Fprintf(w, "#%02X", c)
			} else {
				w.WriteByte(c)
			}
		}
	case Number:
		w.WriteString(string(t))
	case Bool:
		if t {
			w.WriteString("true")
		} else {
			w.WriteString("false")
		}
	case String:
		w.WriteByte('(')
		for _, c := range []byte(t) {
			switch c {
			case '(', ')', '\\':
				w.WriteByte('\\')
				w.WriteByte(c)
			case '\r':
				w.WriteString(`\r`)
			case '\n':
				w.WriteString(`\n`)
			default:
				w.WriteByte(c)
			}
		}
		w.WriteByte(')')
	case HexString:
		fmt.Fprintf(w, "<%X>", []byte(t))
	case Ref:
		fmt.Fprintf(w, "%d %d R", t.Num, t.Gen)
	case Array:
		w.WriteByte('[')
		for i, x := range t {
			if i > 0 {
				w.WriteByte(' ')
			}
			Serialize(w, x)
		}
		w.WriteByte(']')
	case Dict:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		w.WriteString("<<")
		for _, k := range keys {
			Serialize(w, Name(k))
			w.WriteByte(' ')
			Serialize(w, t[k])
		}
		w.WriteString(">>")
	case *Stream:
		dict := Dict{}
		for k, v := range t.Dict {
			dict[k] = v
		}
		dict["Length"] = Int(len(t.Data))
		Serialize(w, dict)
		w.WriteString("\nstream\n")
		w.Write(t.Data)
		w.WriteString("\nendstream")
	default:
		panic(fmt.Sprintf("pdfdoc: cannot serialize %T", v))
	}
}

// Int makes a Number from an integer.
func Int(i int) Number { return Number(strconv.Itoa(i)) }

// Real makes a Number from a float with at most 2 decimals.
func Real(f float64) Number { return Number(strconv.FormatFloat(f, 'f', 2, 64)) }

// Bytes serialises one value.
func Bytes(v Value) []byte {
	var b bytes.Buffer
	Serialize(&b, v)
	return b.Bytes()
}

// writeXref appends a classic cross-reference table for offs (object number
// → byte offset) and returns the table's offset.
func writeXref(w *bytes.Buffer, offs map[int]int64, includeZero bool) int64 {
	start := int64(w.Len())
	nums := make([]int, 0, len(offs))
	for n := range offs {
		nums = append(nums, n)
	}
	if includeZero {
		nums = append(nums, 0)
	}
	sort.Ints(nums)
	w.WriteString("xref\n")
	for i := 0; i < len(nums); {
		j := i
		for j+1 < len(nums) && nums[j+1] == nums[j]+1 {
			j++
		}
		fmt.Fprintf(w, "%d %d\n", nums[i], j-i+1)
		for k := i; k <= j; k++ {
			if nums[k] == 0 {
				w.WriteString("0000000000 65535 f\r\n")
			} else {
				fmt.Fprintf(w, "%010d 00000 n\r\n", offs[nums[k]])
			}
		}
		i = j + 1
	}
	return start
}

// AppendIncremental appends an incremental update to the parsed file: each
// body is the serialised object (dictionary or stream text) for that object
// number, new or replacing an existing one. The trailer keeps /Root, /Info
// and /ID and points /Prev at the previous cross-reference section.
func (d *Doc) AppendIncremental(bodies map[int][]byte) []byte {
	var w bytes.Buffer
	w.Write(d.b)
	if !bytes.HasSuffix(d.b, []byte("\n")) {
		w.WriteByte('\n')
	}
	offs := map[int]int64{}
	nums := make([]int, 0, len(bodies))
	maxNum := d.Size - 1
	for n := range bodies {
		nums = append(nums, n)
		maxNum = max(maxNum, n)
	}
	sort.Ints(nums)
	for _, n := range nums {
		offs[n] = int64(w.Len())
		fmt.Fprintf(&w, "%d 0 obj\n", n)
		w.Write(bodies[n])
		w.WriteString("\nendobj\n")
	}
	xref := writeXref(&w, offs, false)
	tr := Dict{}
	for k, v := range d.Trailer {
		if k != "Prev" && k != "XRefStm" {
			tr[k] = v
		}
	}
	tr["Size"] = Int(maxNum + 1)
	tr["Prev"] = Number(strconv.FormatInt(d.StartXref, 10))
	w.WriteString("trailer\n")
	Serialize(&w, tr)
	fmt.Fprintf(&w, "\nstartxref\n%d\n%%%%EOF\n", xref)
	return w.Bytes()
}

// ExtractPages writes a new, self-contained PDF holding the given pages
// (0-based, in the order given) of src. References from the copied pages to
// other pages (link destinations) become null so no other page is pulled in.
func ExtractPages(src []byte, pages []int) ([]byte, error) {
	d, err := Parse(src)
	if err != nil {
		return nil, err
	}
	refs, err := d.PageRefs()
	if err != nil {
		return nil, err
	}
	keep := map[int]bool{}
	for _, p := range pages {
		if p < 0 || p >= len(refs) {
			return nil, fmt.Errorf("pdfdoc: page %d out of range (%d pages)", p+1, len(refs))
		}
		keep[refs[p].Num] = true
	}
	newNum := map[int]int{}
	var order []int
	next := 3 // 1 catalogue, 2 page tree
	assign := func(n int) int {
		if m, ok := newNum[n]; ok {
			return m
		}
		newNum[n] = next
		order = append(order, n)
		next++
		return newNum[n]
	}
	for _, p := range pages {
		assign(refs[p].Num)
	}
	var remap func(v Value) (Value, error)
	remap = func(v Value) (Value, error) {
		switch t := v.(type) {
		case Ref:
			if !keep[t.Num] {
				x, err := d.Object(t.Num)
				if err != nil {
					return nil, err
				}
				var dict Dict
				switch y := x.(type) {
				case Dict:
					dict = y
				case *Stream:
					dict = y.Dict
				}
				if ty, _ := dict["Type"].(Name); ty == "Page" || ty == "Pages" || ty == "Catalog" {
					return Null{}, nil
				}
			}
			return Ref{Num: assign(t.Num)}, nil
		case Array:
			out := make(Array, len(t))
			for i, x := range t {
				y, err := remap(x)
				if err != nil {
					return nil, err
				}
				out[i] = y
			}
			return out, nil
		case Dict:
			out := Dict{}
			for k, x := range t {
				y, err := remap(x)
				if err != nil {
					return nil, err
				}
				out[k] = y
			}
			return out, nil
		case *Stream:
			nd, err := remap(t.Dict)
			if err != nil {
				return nil, err
			}
			return &Stream{Dict: nd.(Dict), Data: t.Data}, nil
		}
		return v, nil
	}
	bodies := map[int][]byte{}
	for i := 0; i < len(order); i++ {
		old := order[i]
		var v Value
		if keep[old] {
			pd, err := d.PageDict(Ref{Num: old})
			if err != nil {
				return nil, err
			}
			delete(pd, "Parent")
			v = pd
		} else if v, err = d.Object(old); err != nil {
			return nil, err
		}
		nv, err := remap(v)
		if err != nil {
			return nil, err
		}
		if keep[old] {
			nv.(Dict)["Parent"] = Ref{Num: 2}
		}
		bodies[newNum[old]] = Bytes(nv)
	}
	kids := Array{}
	for _, p := range pages {
		kids = append(kids, Ref{Num: newNum[refs[p].Num]})
	}
	bodies[1] = Bytes(Dict{"Type": Name("Catalog"), "Pages": Ref{Num: 2}})
	bodies[2] = Bytes(Dict{"Type": Name("Pages"), "Kids": kids, "Count": Int(len(kids))})
	return writeFile(bodies, next, Dict{})
}

// writeFile writes a complete PDF from object bodies 1..size-1 with object 1
// as the catalogue.
func writeFile(bodies map[int][]byte, size int, extraTrailer Dict) ([]byte, error) {
	var w bytes.Buffer
	w.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offs := map[int]int64{}
	for n := 1; n < size; n++ {
		b, ok := bodies[n]
		if !ok {
			return nil, fmt.Errorf("pdfdoc: object %d missing", n)
		}
		offs[n] = int64(w.Len())
		fmt.Fprintf(&w, "%d 0 obj\n", n)
		w.Write(b)
		w.WriteString("\nendobj\n")
	}
	xref := writeXref(&w, offs, true)
	tr := Dict{"Size": Int(size), "Root": Ref{Num: 1}}
	for k, v := range extraTrailer {
		tr[k] = v
	}
	w.WriteString("trailer\n")
	Serialize(&w, tr)
	fmt.Fprintf(&w, "\nstartxref\n%d\n%%%%EOF\n", xref)
	return w.Bytes(), nil
}

// SimplePDF writes a plain PDF with one Helvetica text page per entry (A4
// portrait). Records uses it for test documents and verification fixtures.
func SimplePDF(pages [][]string) []byte {
	bodies := map[int][]byte{}
	bodies[3] = Bytes(Dict{"Type": Name("Font"), "Subtype": Name("Type1"), "BaseFont": Name("Helvetica"), "Encoding": Name("WinAnsiEncoding")})
	kids := Array{}
	n := 4
	for _, lines := range pages {
		var c bytes.Buffer
		c.WriteString("BT /F1 11 Tf 56 780 Td 14 TL\n")
		for _, l := range lines {
			Serialize(&c, String(l))
			c.WriteString(" Tj T*\n")
		}
		c.WriteString("ET")
		bodies[n+1] = Bytes(&Stream{Dict: Dict{}, Data: c.Bytes()})
		bodies[n] = Bytes(Dict{"Type": Name("Page"), "Parent": Ref{Num: 2}, "MediaBox": Array{Int(0), Int(0), Real(595.28), Real(841.89)},
			"Resources": Dict{"Font": Dict{"F1": Ref{Num: 3}}}, "Contents": Ref{Num: n + 1}})
		kids = append(kids, Ref{Num: n})
		n += 2
	}
	bodies[1] = Bytes(Dict{"Type": Name("Catalog"), "Pages": Ref{Num: 2}})
	bodies[2] = Bytes(Dict{"Type": Name("Pages"), "Kids": kids, "Count": Int(len(kids))})
	out, _ := writeFile(bodies, n, Dict{})
	return out
}
