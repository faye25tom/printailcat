package appinit

import "strings"

func appendDisabledFeature(existing, feature string) string {
	feature = strings.TrimSpace(feature)
	if feature == "" {
		return existing
	}
	parts := strings.Split(existing, ",")
	out := make([]string, 0, len(parts)+1)
	seen := false
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		if strings.EqualFold(trimmed, feature) {
			seen = true
		}
		out = append(out, trimmed)
	}
	if !seen {
		out = append(out, feature)
	}
	return strings.Join(out, ",")
}
