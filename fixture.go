package dqrulebench

import "strings"

// demoRules returns the seven canonical rules with a configurable phone
// pattern (the evidence scenario starts from an unanchored v1 pattern and
// edits it to the anchored fixed pattern).
func demoRules(phonePattern string) []Rule {
	rules := CanonicalRules()
	for i := range rules {
		if rules[i].ID == "r_phone_bad" {
			rules[i].Params = map[string]any{"pattern": phonePattern}
		}
	}
	return rules
}

// demoSamples returns 14 fixed samples. Exactly s01 and s02 violate the phone
// format; the other rules produce a stable total of 20 hits per full run.
func demoSamples() []Sample {
	long50 := strings.Repeat("名", 50)
	long51 := strings.Repeat("长", 51)
	blank := "   \t"
	mk := func(id, phone string, age any, name any, email, status string, hasName bool) Sample {
		fields := map[string]any{"age": age, "email": email, "status": status}
		if phone != "__MISSING__" {
			fields["phone"] = phone
		}
		if hasName {
			fields["name"] = name
		}
		return Sample{ID: id, Object: DataObject{ID: "obj-" + id, Fields: fields}}
	}
	samples := []Sample{
		mk("s01", "12345", 30, "张三", "zhang@example.com", "active", true),
		mk("s02", "1380013800", 121, "李四", "li@example.com", "blocked", true),
		mk("s03", "13800138000", 0, "王五", "wang@example.com", "active", true),
		mk("s04", "13912345678", 120, long50, "zhao4@example.com", "active", true),
		mk("s05", "13700001111", -1, long51, "bad-email", "blocked", true),
		mk("s06", "", 25, blank, "a@b.com", "active", true),
		mk("s07", "__MISSING__", 40, nil, "zhaolei@bad", "active", false),
		mk("s08", "15012345678", 60, "赵六", "zhao@sub.example.cn", "blocked", true),
		mk("s09", "18600001234", "unknown", "钱七", "qian@example.com", "active", true),
		mk("s10", "13511112222", 200, "孙八", "sun@example.com", "active", true),
		mk("s11", "13633334444", 22, "周九", "zhou@example.com", "blocked", true),
		mk("s12", "13755556666", 33, "吴十", "no-domain", "blocked", true),
		mk("s13", "13877778888", 44, long51, "zheng@example.com", "active", true),
		mk("s14", "13999990000", 55, "  \n", "wang12@example.com", "active", true),
	}
	return attachDemoExpectations(samples)
}

// attachDemoExpectations seeds explicit expected results for the fixed demo
// samples. Most expectations match the engine outcome; s04 deliberately
// records a boundary expectation (50 chars should be "too long") that the
// len_gt threshold-50 rule disagrees with, producing a visible conflict.
func attachDemoExpectations(samples []Sample) []Sample {
	expected := map[string]map[string]bool{
		"s01": {"r_phone_bad": true, "r_phone_escalate": true},
		"s02": {"r_age_range": true, "r_phone_bad": true, "r_phone_escalate": true, "r_status_blocked": true},
		"s03": {"r_age_range": false},
		"s04": {"r_name_too_long": true},
		"s05": {"r_age_range": true, "r_name_too_long": true, "r_email_bad": true, "r_status_blocked": true, "r_phone_bad": false, "r_phone_escalate": false},
		"s06": {"r_name_empty": true, "r_phone_bad": false},
		"s07": {"r_name_empty": true, "r_email_bad": true, "r_phone_bad": false},
		"s08": {"r_status_blocked": true, "r_phone_bad": false},
		"s09": {"r_age_range": false, "r_phone_bad": false},
		"s10": {"r_age_range": true},
		"s11": {"r_status_blocked": true},
		"s12": {"r_email_bad": true, "r_status_blocked": true},
		"s13": {"r_name_too_long": true},
		"s14": {"r_name_empty": true},
	}
	for i := range samples {
		if exp, ok := expected[samples[i].ID]; ok {
			samples[i].Expected = exp
		}
		if samples[i].ID == "s09" {
			samples[i].ExpectedError = map[string]bool{"r_age_range": true}
		}
	}
	return samples
}

// newDemoBench builds a bench with the seven rules and 14 fixed samples.
func newDemoBench(dir, phonePattern string) *Bench {
	store, err := OpenStore(dir)
	if err != nil {
		panic(err)
	}
	bench := NewBench(store)
	for _, rule := range demoRules(phonePattern) {
		if _, err := store.CreateRule(rule); err != nil {
			panic(err)
		}
	}
	for _, sm := range demoSamples() {
		if _, err := store.AddSample(sm); err != nil {
			panic(err)
		}
	}
	return bench
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += " "
		}
		out += id
	}
	return out
}

func bracket(ids []string) string { return "[" + joinIDs(ids) + "]" }
