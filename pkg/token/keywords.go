package token

// Keywords returns a map of all JavaScript keyword strings.
func Keywords() map[string]struct{} {
	m := make(map[string]struct{}, len(keywords))
	for k := range keywords {
		m[k] = struct{}{}
	}
	return m
}
