package intent

import "testing"

func sampleSnapshot() Snapshot {
	return Snapshot{
		LinkID:    "link-1",
		Domain:    "cdn.example.com",
		MIME:      "application/zip",
		FileType:  "ZIP 压缩包",
		Ext:       ".zip",
		SizeBytes: 2_048_000,
		SourceChain: []SourceHop{
			{Label: "入口页", URL: "https://portal.example.cn/download", Domain: "portal.example.cn", Kind: "entry"},
			{Label: "CDN", URL: "https://cdn.example.com/f.zip", Domain: "cdn.example.com", Kind: "cdn"},
		},
	}
}

func TestFingerprintStableAndSensitive(t *testing.T) {
	base := sampleSnapshot()
	fp1 := base.Fingerprint()
	fp2 := base.Fingerprint()
	if fp1 != fp2 {
		t.Fatalf("fingerprint not deterministic: %q vs %q", fp1, fp2)
	}
	if len(fp1) != 64 {
		t.Fatalf("expected sha256 hex length 64, got %d", len(fp1))
	}

	cases := map[string]func(*Snapshot){
		"domain": func(s *Snapshot) { s.Domain = "other.example.net" },
		"type":   func(s *Snapshot) { s.MIME = "application/pdf" },
		"size":   func(s *Snapshot) { s.SizeBytes += 1 },
		"chain":  func(s *Snapshot) { s.SourceChain[0].URL = "https://changed.example.org/x" },
	}
	for name, mutate := range cases {
		changed := sampleSnapshot()
		mutate(&changed)
		if changed.Fingerprint() == fp1 {
			t.Fatalf("fingerprint unchanged after %s change", name)
		}
	}

	// www normalization must not create a false mismatch.
	www := sampleSnapshot()
	www.Domain = "www.cdn.example.com"
	if www.Fingerprint() != fp1 {
		t.Fatalf("www prefix should normalize in binding")
	}
}

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		0:             "0 B",
		512:           "512 B",
		1024:          "1.0 KB",
		1_536_000:     "1.5 MB",
		2_516_582:     "2.4 MB",
		5_242_880:     "5.0 MB",
		1_073_741_824: "1.0 GB",
	}
	for size, want := range cases {
		if got := HumanSize(size); got != want {
			t.Errorf("HumanSize(%d) = %q, want %q", size, got, want)
		}
	}
}

func TestNormalizeDomain(t *testing.T) {
	cases := map[string]string{
		"https://WWW.Example.COM/a/b":                "example.com",
		"cdn.files-example.com":                      "cdn.files-example.com",
		"http://mirror.resources-example.org:8443/p": "mirror.resources-example.org",
	}
	for input, want := range cases {
		if got := NormalizeDomain(input); got != want {
			t.Errorf("NormalizeDomain(%q) = %q, want %q", input, got, want)
		}
	}
}
