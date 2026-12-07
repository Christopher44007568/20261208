package i18n

import "sort"

func sortStrings(s []string) {
	sort.Strings(s)
}

func sortChanges(changes []Change) {
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].Locale != changes[j].Locale {
			return changes[i].Locale < changes[j].Locale
		}
		return changes[i].Key < changes[j].Key
	})
}

func keysFromSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// CloneCatalog returns a deep copy safe for mutation.
func CloneCatalog(cat Catalog) Catalog {
	out := make(Catalog, len(cat))
	for loc, bundle := range cat {
		cp := make(map[string]string, len(bundle))
		for key, val := range bundle {
			cp[key] = val
		}
		out[loc] = cp
	}
	return out
}
