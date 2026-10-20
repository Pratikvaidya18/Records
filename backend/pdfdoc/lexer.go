// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package pdfdoc

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strconv"
)

// maxDepth bounds nesting so hostile input cannot exhaust the stack.
const maxDepth = 256

type lexer struct {
	b          []byte
	pos        int
	depth      int
	resolveLen func(Value) (int, error)
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isDelim(c byte) bool { return bytes.IndexByte([]byte("()<>[]{}/%"), c) >= 0 }

func (l *lexer) skip() {
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		switch {
		case isSpace(c):
			l.pos++
		case c == '%':
			for l.pos < len(l.b) && l.b[l.pos] != '\n' && l.b[l.pos] != '\r' {
				l.pos++
			}
		default:
			return
		}
	}
}

func (l *lexer) token() []byte {
	l.skip()
	s := l.pos
	for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelim(l.b[l.pos]) {
		l.pos++
	}
	return l.b[s:l.pos]
}

func (l *lexer) int() (int, error) {
	t := l.token()
	return strconv.Atoi(string(t))
}

// keyword consumes kw when it is the next token.
func (l *lexer) keyword(kw string) bool {
	save := l.pos
	if string(l.token()) == kw {
		return true
	}
	l.pos = save
	return false
}

func (l *lexer) value() (Value, error) {
	l.depth++
	defer func() { l.depth-- }()
	if l.depth > maxDepth {
		return nil, fmt.Errorf("nesting too deep")
	}
	l.skip()
	if l.pos >= len(l.b) {
		return nil, fmt.Errorf("unexpected end of data")
	}
	c := l.b[l.pos]
	switch {
	case c == '/':
		l.pos++
		s := l.pos
		for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelim(l.b[l.pos]) {
			l.pos++
		}
		return Name(decodeName(l.b[s:l.pos])), nil
	case c == '<' && l.pos+1 < len(l.b) && l.b[l.pos+1] == '<':
		l.pos += 2
		d := Dict{}
		for {
			l.skip()
			if l.pos+1 < len(l.b) && l.b[l.pos] == '>' && l.b[l.pos+1] == '>' {
				l.pos += 2
				return d, nil
			}
			k, err := l.value()
			if err != nil {
				return nil, err
			}
			name, ok := k.(Name)
			if !ok {
				return nil, fmt.Errorf("dictionary key is not a name")
			}
			v, err := l.value()
			if err != nil {
				return nil, err
			}
			d[string(name)] = v
		}
	case c == '<':
		l.pos++
		e := bytes.IndexByte(l.b[l.pos:], '>')
		if e < 0 {
			return nil, fmt.Errorf("unterminated hex string")
		}
		raw := bytes.Map(func(r rune) rune {
			if isSpace(byte(r)) {
				return -1
			}
			return r
		}, l.b[l.pos:l.pos+e])
		l.pos += e + 1
		if len(raw)%2 == 1 {
			raw = append(raw, '0')
		}
		out, err := hex.DecodeString(string(raw))
		if err != nil {
			return nil, fmt.Errorf("bad hex string")
		}
		return HexString(out), nil
	case c == '[':
		l.pos++
		arr := Array{}
		for {
			l.skip()
			if l.pos < len(l.b) && l.b[l.pos] == ']' {
				l.pos++
				return arr, nil
			}
			v, err := l.value()
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
	case c == '(':
		return l.literal()
	case c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9'):
		t := l.token()
		// "n g R" is a reference.
		save := l.pos
		if _, err := strconv.Atoi(string(t)); err == nil {
			g := l.token()
			if _, err := strconv.Atoi(string(g)); err == nil && l.keyword("R") {
				n, _ := strconv.Atoi(string(t))
				gi, _ := strconv.Atoi(string(g))
				return Ref{Num: n, Gen: gi}, nil
			}
			l.pos = save
		}
		if _, err := strconv.ParseFloat(string(t), 64); err != nil {
			return nil, fmt.Errorf("bad number %q", t)
		}
		return Number(t), nil
	default:
		t := l.token()
		switch string(t) {
		case "true":
			return Bool(true), nil
		case "false":
			return Bool(false), nil
		case "null":
			return Null{}, nil
		}
		return nil, fmt.Errorf("unexpected token %q", t)
	}
}

func decodeName(b []byte) string {
	if bytes.IndexByte(b, '#') < 0 {
		return string(b)
	}
	var out []byte
	for i := 0; i < len(b); i++ {
		if b[i] == '#' && i+2 < len(b) {
			if v, err := strconv.ParseUint(string(b[i+1:i+3]), 16, 8); err == nil {
				out = append(out, byte(v))
				i += 2
				continue
			}
		}
		out = append(out, b[i])
	}
	return string(out)
}

func (l *lexer) literal() (Value, error) {
	l.pos++ // (
	var out []byte
	depth := 1
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		l.pos++
		switch c {
		case '(':
			depth++
			out = append(out, c)
		case ')':
			depth--
			if depth == 0 {
				return String(out), nil
			}
			out = append(out, c)
		case '\\':
			if l.pos >= len(l.b) {
				return nil, fmt.Errorf("unterminated string")
			}
			e := l.b[l.pos]
			l.pos++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\r':
				if l.pos < len(l.b) && l.b[l.pos] == '\n' {
					l.pos++
				}
			case '\n':
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && l.pos < len(l.b) && l.b[l.pos] >= '0' && l.b[l.pos] <= '7'; k++ {
						v = v*8 + int(l.b[l.pos]-'0')
						l.pos++
					}
					out = append(out, byte(v))
				} else {
					out = append(out, e)
				}
			}
		default:
			out = append(out, c)
		}
	}
	return nil, fmt.Errorf("unterminated string")
}

func (l *lexer) stream(d Dict) (*Stream, error) {
	// "stream" is followed by CRLF or LF (ISO 32000-1, 7.3.8.1).
	if l.pos < len(l.b) && l.b[l.pos] == '\r' {
		l.pos++
	}
	if l.pos < len(l.b) && l.b[l.pos] == '\n' {
		l.pos++
	}
	if l.resolveLen == nil {
		return nil, fmt.Errorf("stream length cannot be resolved")
	}
	n, err := l.resolveLen(d["Length"])
	if err != nil {
		return nil, err
	}
	if n < 0 || l.pos+n > len(l.b) {
		return nil, fmt.Errorf("stream length out of range")
	}
	data := l.b[l.pos : l.pos+n]
	l.pos += n
	if !l.keyword("endstream") {
		return nil, fmt.Errorf("stream not followed by endstream")
	}
	return &Stream{Dict: d, Data: data}, nil
}
