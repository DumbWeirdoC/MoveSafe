package main

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
	"unicode/utf8"
)

// Read just the local LinkInfo target. Never launch, resolve or follow a .lnk.
// Layout: MS-SHLLINK sections 2.1 to 2.3.
func shortcut(b []byte) (string, bool) {
	le := binary.LittleEndian
	if len(b) < 76 || le.Uint32(b) != 76 || !bytes.Equal(b[4:20], []byte{1, 20, 2, 0, 0, 0, 0, 0, 192, 0, 0, 0, 0, 0, 0, 70}) {
		return "", false
	}
	flags := le.Uint32(b[20:])
	if flags&2 == 0 || flags&0x100 != 0 {
		return "", false
	}
	data := b[76:]
	if flags&1 != 0 {
		if len(data) < 2 {
			return "", false
		}
		n := 2 + int(le.Uint16(data))
		if n > len(data) {
			return "", false
		}
		data = data[n:]
	}
	if len(data) < 28 {
		return "", false
	}
	size := int(le.Uint32(data))
	header := int(le.Uint32(data[4:]))
	if size < 28 || size > len(data) || header < 28 || header > size || le.Uint32(data[8:])&1 == 0 {
		return "", false
	}
	data = data[:size]
	field := func(at int, wide bool) (string, bool) {
		off := int(le.Uint32(data[at:]))
		if off < header || off >= size {
			return "", false
		}
		s := data[off:]
		if wide {
			var runes []uint16
			for len(s) >= 2 {
				u := le.Uint16(s)
				if u == 0 {
					return string(utf16.Decode(runes)), true
				}
				runes = append(runes, u)
				s = s[2:]
			}
		} else if end := bytes.IndexByte(s, 0); end >= 0 && utf8.Valid(s[:end]) {
			return string(s[:end]), true
		}
		return "", false
	}
	a, c, wide := 16, 24, false
	if header >= 36 && le.Uint32(data[28:]) != 0 {
		a, c, wide = 28, 32, true
	}
	path, ok := field(a, wide)
	if !ok || path == "" {
		return "", false
	}
	suffix, ok := field(c, wide)
	return path + suffix, ok
}
