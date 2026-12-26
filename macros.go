package main

import (
	"bytes"
	"encoding/binary"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// macro is one configured MacroButton, as shown in the property inspector.
type macro struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Mode string `json:"mode"` // "toggle", "push" or "" if unknown
}

var (
	macroRe   = regexp.MustCompile(`(?s)<MacroButton\s([^>]*)>(.*?)</MacroButton>`)
	attrRe    = regexp.MustCompile(`(\w+)\s*=\s*['"]([^'"]*)['"]`)
	nameRe    = regexp.MustCompile(`(?s)<MB_Name>(.*?)</MB_Name>`)
	requestRe = regexp.MustCompile(`(?s)<MB_(?:Init|On|Off)Request>\s*[^<\s]`)
)

// parseMacros reads the configured buttons from MacroButtonConfig.xml, sorted by
// number. Buttons without name and script are left out. The file counts from 1,
// the API from 0. Regular expressions tolerate unescaped characters in scripts.
func parseMacros(b []byte) []macro {
	list := []macro{}
	for _, m := range macroRe.FindAllStringSubmatch(decode(b), -1) {
		attr := map[string]string{}
		for _, a := range attrRe.FindAllStringSubmatch(m[1], -1) {
			attr[a[1]] = a[2]
		}
		n, err := strconv.Atoi(attr["index"])
		if err != nil || n < 1 || n > 80 {
			continue
		}
		e := macro{ID: n - 1}
		if t := nameRe.FindStringSubmatch(m[2]); t != nil {
			e.Name = strings.Join(strings.Fields(html.UnescapeString(t[1])), " ")
		}
		if e.Name == "" && !requestRe.MatchString(m[2]) {
			continue
		}
		switch attr["type"] {
		case "0":
			e.Mode = "push"
		case "1":
			e.Mode = "toggle" // "2 positions" in the MacroButtons app
		}
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

// decode accepts UTF-8, UTF-16 with byte order mark, and Latin-1 as a last resort.
func decode(b []byte) string {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		order = binary.LittleEndian
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		order = binary.BigEndian
	case utf8.Valid(b):
		return string(b)
	default:
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		return string(r)
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 2; i+1 < len(b); i += 2 {
		u = append(u, order.Uint16(b[i:]))
	}
	return string(utf16.Decode(u))
}
