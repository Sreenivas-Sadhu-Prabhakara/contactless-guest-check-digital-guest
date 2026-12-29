package register

import "strings"

// KeyOf folds a name, id number or room for matching: case, spaces and
// punctuation go, so "A. Rao" and "a rao" and "Room 1" and "Room1" are the same
// key. A search and a look-alike check both use it, so that one guest typed two
// ways is not silently two guests.
func KeyOf(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Contains reports whether needle's folded form appears in haystack's folded
// form. Used by the inspection search so a partial, loosely typed name still
// finds the guest.
func Contains(haystack, needle string) bool {
	n := KeyOf(needle)
	if n == "" {
		return false
	}
	return strings.Contains(KeyOf(haystack), n)
}

// yesNo normalises a yes/no field. Anything that is not plainly "yes" or "no"
// comes back "unknown", never silently "no".
func yesNo(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "y", "true":
		return "yes"
	case "no", "n", "false":
		return "no"
	default:
		return "unknown"
	}
}
