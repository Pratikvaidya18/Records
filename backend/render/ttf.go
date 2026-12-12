package render

import (
	"encoding/binary"
	"fmt"
)

// ttfFont is a minimal, read-only TrueType metrics reader used by the Chromium
// path to mirror direct_pdf.py's PyMuPDF checks: Font.has_glyph (cmap lookup)
// and Font.text_length (sum of unkerned hmtx advances / unitsPerEm * size).
// It never rasterises or executes font programs.
type ttfFont struct {
	unitsPerEm uint16
	advances   []uint16
	cmap       map[rune]uint16
}

func parseTTF(b []byte) (*ttfFont, error) {
	if len(b) < 12 {
		return nil, fmt.Errorf("FONT_PARSE short header")
	}
	n := int(binary.BigEndian.Uint16(b[4:6]))
	tables := map[string][]byte{}
	for i := 0; i < n; i++ {
		o := 12 + 16*i
		if o+16 > len(b) {
			return nil, fmt.Errorf("FONT_PARSE table directory")
		}
		tag := string(b[o : o+4])
		off := int(binary.BigEndian.Uint32(b[o+8 : o+12]))
		ln := int(binary.BigEndian.Uint32(b[o+12 : o+16]))
		if off < 0 || ln < 0 || off+ln > len(b) || off+ln < off {
			return nil, fmt.Errorf("FONT_PARSE table %q bounds", tag)
		}
		tables[tag] = b[off : off+ln]
	}
	head, hhea, hmtx, cmap := tables["head"], tables["hhea"], tables["hmtx"], tables["cmap"]
	if len(head) < 54 || len(hhea) < 36 || cmap == nil || hmtx == nil {
		return nil, fmt.Errorf("FONT_PARSE missing required tables")
	}
	f := &ttfFont{unitsPerEm: binary.BigEndian.Uint16(head[18:20]), cmap: map[rune]uint16{}}
	if f.unitsPerEm == 0 {
		return nil, fmt.Errorf("FONT_PARSE unitsPerEm")
	}
	nh := int(binary.BigEndian.Uint16(hhea[34:36]))
	if nh == 0 || 4*nh > len(hmtx) {
		return nil, fmt.Errorf("FONT_PARSE hmtx")
	}
	for i := 0; i < nh; i++ {
		f.advances = append(f.advances, binary.BigEndian.Uint16(hmtx[4*i:4*i+2]))
	}
	if err := f.readCmap(cmap); err != nil {
		return nil, err
	}
	return f, nil
}

// readCmap prefers a Windows UCS-4 (3,10) format 12 subtable, as FreeType does
// when selecting a Unicode charmap, then (3,1)/(0,*) format 4.
func (f *ttfFont) readCmap(c []byte) error {
	if len(c) < 4 {
		return fmt.Errorf("FONT_PARSE cmap")
	}
	n := int(binary.BigEndian.Uint16(c[2:4]))
	best, bestRank := -1, 0
	for i := 0; i < n; i++ {
		o := 4 + 8*i
		if o+8 > len(c) {
			return fmt.Errorf("FONT_PARSE cmap records")
		}
		pid, eid := binary.BigEndian.Uint16(c[o:o+2]), binary.BigEndian.Uint16(c[o+2:o+4])
		off := int(binary.BigEndian.Uint32(c[o+4 : o+8]))
		if off+4 > len(c) {
			continue
		}
		format := binary.BigEndian.Uint16(c[off : off+2])
		rank := 0
		switch {
		case pid == 3 && eid == 10 && format == 12:
			rank = 4
		case pid == 0 && format == 12:
			rank = 3
		case pid == 3 && eid == 1 && format == 4:
			rank = 2
		case pid == 0 && format == 4:
			rank = 1
		}
		if rank > bestRank {
			best, bestRank = off, rank
		}
	}
	if best < 0 {
		return fmt.Errorf("FONT_PARSE no unicode cmap")
	}
	t := c[best:]
	switch binary.BigEndian.Uint16(t[0:2]) {
	case 4:
		if len(t) < 14 {
			return fmt.Errorf("FONT_PARSE cmap4")
		}
		segX2 := int(binary.BigEndian.Uint16(t[6:8]))
		if 16+4*segX2 > len(t) {
			return fmt.Errorf("FONT_PARSE cmap4 segments")
		}
		ends, starts := t[14:14+segX2], t[16+segX2:16+2*segX2]
		deltas, ranges := t[16+2*segX2:16+3*segX2], t[16+3*segX2:16+4*segX2]
		for s := 0; s < segX2/2; s++ {
			end := binary.BigEndian.Uint16(ends[2*s:])
			start := binary.BigEndian.Uint16(starts[2*s:])
			delta := binary.BigEndian.Uint16(deltas[2*s:])
			ro := int(binary.BigEndian.Uint16(ranges[2*s:]))
			for ch := uint32(start); ch <= uint32(end) && ch != 0xFFFF; ch++ {
				var g uint16
				if ro == 0 {
					g = uint16(ch) + delta
				} else {
					p := 16 + 3*segX2 + 2*s + ro + 2*int(ch-uint32(start))
					if p+2 > len(t) {
						return fmt.Errorf("FONT_PARSE cmap4 glyph index")
					}
					g = binary.BigEndian.Uint16(t[p:])
					if g != 0 {
						g += delta
					}
				}
				if g != 0 {
					f.cmap[rune(ch)] = g
				}
			}
		}
	case 12:
		if len(t) < 16 {
			return fmt.Errorf("FONT_PARSE cmap12")
		}
		ng := int(binary.BigEndian.Uint32(t[12:16]))
		if ng < 0 || 16+12*ng > len(t) {
			return fmt.Errorf("FONT_PARSE cmap12 groups")
		}
		for i := 0; i < ng; i++ {
			o := 16 + 12*i
			s, e, g := binary.BigEndian.Uint32(t[o:]), binary.BigEndian.Uint32(t[o+4:]), binary.BigEndian.Uint32(t[o+8:])
			if e < s || e-s > 0x10FFFF {
				return fmt.Errorf("FONT_PARSE cmap12 group")
			}
			for ch := s; ch <= e; ch++ {
				if gid := g + (ch - s); gid != 0 && gid <= 0xFFFF {
					f.cmap[rune(ch)] = uint16(gid)
				}
			}
		}
	default:
		return fmt.Errorf("FONT_PARSE unsupported cmap format")
	}
	return nil
}

func (f *ttfFont) hasGlyph(r rune) bool { return f.cmap[r] != 0 }

func (f *ttfFont) advance(r rune) float64 {
	g := int(f.cmap[r])
	if g >= len(f.advances) {
		g = len(f.advances) - 1
	}
	return float64(f.advances[g]) / float64(f.unitsPerEm)
}

// textLength mirrors fitz.Font.text_length: unkerned advance sum * fontsize.
func (f *ttfFont) textLength(s string, size float64) float64 {
	w := 0.0
	for _, r := range s {
		w += f.advance(r)
	}
	return w * size
}
