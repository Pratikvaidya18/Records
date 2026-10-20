// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// A small QR code encoder (ISO/IEC 18004, byte mode, error correction level
// M, versions 1–15) for the two-factor enrolment link, so no third-party
// library or service ever sees the shared secret. Output is an SVG of dark
// modules. The construction follows the standard: finder, separator, timing
// and alignment patterns, format and version information, Reed–Solomon
// error correction over GF(256) with polynomial 0x11D, block interleaving,
// zig-zag placement and the mask with the lowest penalty.

import (
	"errors"
	"fmt"
	"strings"
)

// qrBlocksM: per version (index 1–15), the level-M block layout as
// {ec codewords per block, blocks of group 1, data per block in group 1,
// blocks of group 2, data per block in group 2}.
var qrBlocksM = [16][5]int{{}, {10, 1, 16, 0, 0}, {16, 1, 28, 0, 0}, {26, 1, 44, 0, 0}, {18, 2, 32, 0, 0}, {24, 2, 43, 0, 0},
	{16, 4, 27, 0, 0}, {18, 4, 31, 0, 0}, {22, 2, 38, 2, 39}, {22, 3, 36, 2, 37}, {26, 4, 43, 1, 44},
	{30, 1, 50, 4, 51}, {22, 6, 36, 2, 37}, {22, 8, 37, 1, 38}, {24, 4, 40, 5, 41}, {24, 5, 41, 5, 42}}

var qrAlign = [16][]int{{}, {}, {6, 18}, {6, 22}, {6, 26}, {6, 30}, {6, 34}, {6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50},
	{6, 30, 54}, {6, 32, 58}, {6, 34, 62}, {6, 26, 46, 66}, {6, 26, 48, 70}}

func qrGFMul(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = (z << 1) ^ ((z >> 7) * 0x11D)
		z ^= int((y>>uint(i))&1) * int(x)
	}
	return byte(z)
}

func qrRSDivisor(degree int) []byte {
	res := make([]byte, degree)
	res[degree-1] = 1
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := range res {
			res[j] = qrGFMul(res[j], root)
			if j+1 < len(res) {
				res[j] ^= res[j+1]
			}
		}
		root = qrGFMul(root, 0x02)
	}
	return res
}

func qrRSRemainder(data, div []byte) []byte {
	res := make([]byte, len(div))
	for _, b := range data {
		f := b ^ res[0]
		copy(res, res[1:])
		res[len(res)-1] = 0
		for i, c := range div {
			res[i] ^= qrGFMul(c, f)
		}
	}
	return res
}

type qrCode struct {
	size     int
	mod, fn  [][]bool
	version  int
	dataBits []byte
}

func (q *qrCode) set(x, y int, dark bool) { q.mod[y][x], q.fn[y][x] = dark, true }

// qrEncode encodes text in byte mode at level M in the smallest version.
func qrEncode(text string) (*qrCode, error) {
	data := []byte(text)
	ver := 0
	for v := 1; v <= 15; v++ {
		b := qrBlocksM[v]
		capBits := (b[1]*b[2] + b[3]*b[4]) * 8
		cc := 8
		if v >= 10 {
			cc = 16
		}
		if 4+cc+len(data)*8 <= capBits {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, errors.New("qr: text too long")
	}
	b := qrBlocksM[ver]
	total := b[1]*b[2] + b[3]*b[4]
	var bits []bool
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (v>>uint(i))&1 == 1)
		}
	}
	put(0b0100, 4)
	if ver >= 10 {
		put(len(data), 16)
	} else {
		put(len(data), 8)
	}
	for _, c := range data {
		put(int(c), 8)
	}
	for i := 0; i < 4 && len(bits) < total*8; i++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	cw := make([]byte, 0, total)
	for i := 0; i < len(bits); i += 8 {
		var x byte
		for j := 0; j < 8; j++ {
			if bits[i+j] {
				x |= 1 << uint(7-j)
			}
		}
		cw = append(cw, x)
	}
	for p := 0; len(cw) < total; p++ {
		cw = append(cw, []byte{0xEC, 0x11}[p%2])
	}
	// blocks, error correction and interleaving
	div := qrRSDivisor(b[0])
	var dataBlocks, ecBlocks [][]byte
	off := 0
	for g := 0; g < 2; g++ {
		for i := 0; i < b[1+2*g]; i++ {
			n := b[2+2*g]
			blk := cw[off : off+n]
			off += n
			dataBlocks = append(dataBlocks, blk)
			ecBlocks = append(ecBlocks, qrRSRemainder(blk, div))
		}
	}
	var out []byte
	for i := 0; i < b[4] || i < b[2]; i++ {
		for _, blk := range dataBlocks {
			if i < len(blk) {
				out = append(out, blk[i])
			}
		}
	}
	for i := 0; i < b[0]; i++ {
		for _, blk := range ecBlocks {
			out = append(out, blk[i])
		}
	}
	q := &qrCode{size: ver*4 + 17, version: ver, dataBits: out}
	q.mod, q.fn = make([][]bool, q.size), make([][]bool, q.size)
	for i := range q.mod {
		q.mod[i], q.fn[i] = make([]bool, q.size), make([]bool, q.size)
	}
	q.drawFunctionPatterns()
	q.drawCodewords()
	best, bestPenalty := 0, -1
	for m := 0; m < 8; m++ {
		q.applyMask(m)
		q.drawFormat(m)
		if p := q.penalty(); bestPenalty < 0 || p < bestPenalty {
			best, bestPenalty = m, p
		}
		q.applyMask(m) // undo (XOR)
	}
	q.applyMask(best)
	q.drawFormat(best)
	return q, nil
}

func (q *qrCode) drawFunctionPatterns() {
	for i := 0; i < q.size; i++ {
		q.set(6, i, i%2 == 0)
		q.set(i, 6, i%2 == 0)
	}
	finder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := cx+dx, cy+dy
				if x < 0 || y < 0 || x >= q.size || y >= q.size {
					continue
				}
				d := max(abs(dx), abs(dy))
				q.set(x, y, d != 2 && d != 4)
			}
		}
	}
	finder(3, 3)
	finder(q.size-4, 3)
	finder(3, q.size-4)
	al := qrAlign[q.version]
	for i, cy := range al {
		for j, cx := range al {
			if (i == 0 && j == 0) || (i == 0 && j == len(al)-1) || (i == len(al)-1 && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					q.set(cx+dx, cy+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	q.drawFormat(0) // reserve the format areas; real bits drawn after masking
	if q.version >= 7 {
		rem := q.version
		for i := 0; i < 12; i++ {
			rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
		}
		bits := q.version<<12 | rem
		for i := 0; i < 18; i++ {
			bit := (bits>>uint(i))&1 == 1
			a, b := q.size-11+i%3, i/3
			q.set(a, b, bit)
			q.set(b, a, bit)
		}
	}
}

func (q *qrCode) drawFormat(mask int) {
	data := 0<<3 | mask // level M = 00
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return (bits>>uint(i))&1 == 1 }
	for i := 0; i <= 5; i++ {
		q.set(8, i, bit(i))
	}
	q.set(8, 7, bit(6))
	q.set(8, 8, bit(7))
	q.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		q.set(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		q.set(q.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		q.set(8, q.size-15+i, bit(i))
	}
	q.set(8, q.size-8, true)
}

func (q *qrCode) drawCodewords() {
	i := 0
	n := len(q.dataBits) * 8
	for right := q.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < q.size; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = q.size - 1 - vert
				}
				if !q.fn[y][x] && i < n {
					q.mod[y][x] = (q.dataBits[i>>3]>>uint(7-(i&7)))&1 == 1
					i++
				}
			}
		}
	}
}

func (q *qrCode) applyMask(m int) {
	for y := 0; y < q.size; y++ {
		for x := 0; x < q.size; x++ {
			var inv bool
			switch m {
			case 0:
				inv = (x+y)%2 == 0
			case 1:
				inv = y%2 == 0
			case 2:
				inv = x%3 == 0
			case 3:
				inv = (x+y)%3 == 0
			case 4:
				inv = (x/3+y/2)%2 == 0
			case 5:
				inv = x*y%2+x*y%3 == 0
			case 6:
				inv = (x*y%2+x*y%3)%2 == 0
			default:
				inv = ((x+y)%2+x*y%3)%2 == 0
			}
			if inv && !q.fn[y][x] {
				q.mod[y][x] = !q.mod[y][x]
			}
		}
	}
}

// penalty applies rules 1 (runs), 2 (2×2 blocks) and 4 (dark balance).
func (q *qrCode) penalty() int {
	p, dark := 0, 0
	for y := 0; y < q.size; y++ {
		for _, horiz := range []bool{true, false} {
			run, prev := 0, false
			for x := 0; x < q.size; x++ {
				c := q.mod[y][x]
				if !horiz {
					c = q.mod[x][y]
				}
				if x > 0 && c == prev {
					run++
					if run == 5 {
						p += 3
					} else if run > 5 {
						p++
					}
				} else {
					run, prev = 1, c
				}
			}
		}
		for x := 0; x < q.size; x++ {
			if q.mod[y][x] {
				dark++
			}
			if x+1 < q.size && y+1 < q.size {
				c := q.mod[y][x]
				if c == q.mod[y][x+1] && c == q.mod[y+1][x] && c == q.mod[y+1][x+1] {
					p += 3
				}
			}
		}
	}
	total := q.size * q.size
	k := abs(dark*20-total*10) / total
	return p + k*10
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// svg renders the code with a 4-module quiet zone.
func (q *qrCode) svg() string {
	var b strings.Builder
	n := q.size + 8
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y := 0; y < q.size; y++ {
		for x := 0; x < q.size; x++ {
			if q.mod[y][x] {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}
