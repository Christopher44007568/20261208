package dqrulebench

// SeedDemoData loads the canonical seven rules and fourteen fixed samples.
// Existing IDs are skipped so repeated seeding is idempotent.
func SeedDemoData(store *Store) (rulesAdded, samplesAdded int) {
	for _, rule := range CanonicalRules() {
		if _, err := store.CreateRule(rule); err == nil {
			rulesAdded++
		}
	}
	for _, sm := range demoSamples() {
		if _, err := store.AddSample(sm); err == nil {
			samplesAdded++
		}
	}
	return rulesAdded, samplesAdded
}
