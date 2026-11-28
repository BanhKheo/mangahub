// Package utils holds small helpers shared by the servers and tools:
// input validation, slugs and logging.
package utils

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
)

var (
	usernameRe = regexp.MustCompile(`^[A-Za-z0-9_]{3,30}$`)
	idRe       = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// ValidateUsername accepts 3-30 letters, digits and underscores.
func ValidateUsername(s string) error {
	if !usernameRe.MatchString(s) {
		return errors.New("username must be 3-30 characters: letters, digits or underscore")
	}
	return nil
}

// ValidateEmail accepts a plain address such as user@example.com.
func ValidateEmail(s string) error {
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") || len(s) > 254 {
		return errors.New("invalid email format")
	}
	return nil
}

// ValidatePassword requires at least 8 characters with a letter and a digit.
func ValidatePassword(s string) error {
	var letter, digit bool
	for _, r := range s {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	if len(s) < 8 || len(s) > 72 || !letter || !digit {
		return errors.New("password must be 8-72 characters and contain at least one letter and one digit")
	}
	return nil
}

// ValidID reports whether s looks like a manga id: lowercase words joined by dashes.
func ValidID(s string) bool {
	return len(s) <= 100 && idRe.MatchString(s)
}

// Slugify turns a title into a manga id: "Attack on Titan!" → "attack-on-titan".
// Long titles are cut at a word boundary.
func Slugify(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.TrimSuffix(b.String(), "-")
	const maxLen = 60
	if len(s) > maxLen {
		if cut := strings.LastIndexByte(s[:maxLen+1], '-'); cut > 0 {
			s = s[:cut]
		} else {
			s = s[:maxLen]
		}
	}
	return s
}

// Truncate shortens s to at most n runes, adding "..." when it cuts.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 3 {
		return string(r[:n])
	}
	return string(r[:n-3]) + "..."
}
