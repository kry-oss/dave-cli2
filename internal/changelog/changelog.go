package changelog

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
)

//go:embed entries.json
var data []byte

// Entry is a single versioned changelog entry.
type Entry struct {
	Version string   `json:"version"`
	Date    string   `json:"date"`
	Changes []string `json:"changes"`
}

// Load parses the embedded entries.json. Returns nil on error.
func Load() []Entry {
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil
	}
	return entries
}

// NewerThan returns entries with a version strictly newer than since.
// Entries are assumed to be newest-first in the JSON; result preserves that order.
// If since is empty, all entries are returned.
func NewerThan(entries []Entry, since string) []Entry {
	if since == "" {
		return entries
	}
	var result []Entry
	for _, e := range entries {
		if compareSemver(e.Version, since) > 0 {
			result = append(result, e)
		}
	}
	return result
}

// compareSemver returns -1, 0, or 1 for a < b, a == b, a > b.
// Expects "vMAJOR.MINOR.PATCH" format; falls back to lexicographic order.
func compareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	for i := range pa {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func parseSemver(v string) [3]int {
	v = strings.TrimPrefix(v, "v")
	parts := strings.SplitN(v, ".", 3)
	var out [3]int
	for i, p := range parts {
		if i >= 3 {
			break
		}
		out[i], _ = strconv.Atoi(p)
	}
	return out
}
