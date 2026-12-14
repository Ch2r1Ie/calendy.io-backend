package app

import (
	"net/mail"
	"strings"
	"unicode/utf8"
)

func ValidEmail(email string) bool {
	if email == "" || utf8.RuneCountInString(email) > maxEmailRunes {
		return false
	}

	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(email[strings.LastIndex(email, "@")+1:], ".")
}

func DisplayName(name, email string) string {
	if name = strings.TrimSpace(name); name != "" {
		return name
	}

	local, _, _ := strings.Cut(email, "@")
	parts := strings.FieldsFunc(local, func(r rune) bool { return r == '.' || r == '_' || r == '-' })
	for i, p := range parts {
		r, size := utf8.DecodeRuneInString(p)
		parts[i] = strings.ToUpper(string(r)) + p[size:]
	}

	if len(parts) == 0 {
		return local
	}

	return strings.Join(parts, " ")
}

func LimitRunes(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	if utf8.RuneCountInString(s) <= n {
		return s
	}

	return string([]rune(s)[:n])
}

func CopyName(name, suffix string, maxRunes int) string {
	room := maxRunes - utf8.RuneCountInString(suffix)
	return strings.TrimSpace(LimitRunes(name, room)) + suffix
}
