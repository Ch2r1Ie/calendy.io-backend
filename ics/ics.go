package ics

import (
	"strings"
	"unicode/utf8"
)

const lineOctets = 75

func Escape(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`).Replace(s)
}

func Param(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '"' || r < 0x20 || r == 0x7f {
			return -1
		}

		return r
	}, s)
	return `"` + s + `"`
}

func Fold(line string) string {
	var b strings.Builder
	n := 0

	for _, r := range line {
		size := utf8.RuneLen(r)
		if n+size > lineOctets {
			b.WriteString("\r\n ")
			n = 1
		}

		b.WriteRune(r)
		n += size
	}

	return b.String()
}
