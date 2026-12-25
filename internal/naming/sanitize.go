// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package naming

import (
	"strings"
	"unicode/utf8"
)

const maxNameBytes = 200

var windowsReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// Sanitize turns an arbitrary string into one safe filename component.
func Sanitize(name string) string {
	var b []rune
	for _, r := range name {
		if r == '\ufeff' || r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			continue
		}
		b = append(b, r)
	}
	var out []rune
	space := false
	for _, r := range b {
		if r == ' ' || r == '\t' {
			if !space {
				out = append(out, ' ')
			}
			space = true
			continue
		}
		space = false
		out = append(out, r)
	}
	s := strings.Trim(string(out), " .")
	if len(s) > maxNameBytes {
		s = s[:maxNameBytes]
		for len(s) > 0 && !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	stem := strings.ToUpper(strings.TrimRight(strings.SplitN(s, ".", 2)[0], " "))
	if windowsReserved[stem] {
		s = "_" + s
	}
	if s == "" {
		return "_"
	}
	return s
}

// SanitizeSubdir sanitises each slash-separated directory segment and rejects
// any traversal attempt before joining.
func SanitizeSubdir(rel string) (string, error) {
	rel = strings.Trim(strings.TrimSpace(rel), "/")
	if rel == "" {
		return "", nil
	}
	parts := strings.Split(rel, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "." || p == ".." || strings.ContainsRune(p, 0) {
			return "", ErrOutsideRoot
		}
		clean = append(clean, Sanitize(p))
	}
	return strings.Join(clean, "/"), nil
}
