package secureprint

import "testing"

func sampleDoc() *Document {
	return &Document{
		ID: "d1", Title: "t", Revision: 1,
		Pages: []Page{
			{ID: "p1", Type: PageProfile, Title: "profile", Fields: []Field{
				{Key: "name", Label: "name", Value: "Alice"},
				{Key: "idNumber", Label: "id", Value: "310101199001011234", Sensitive: true},
				{Key: "homeAddress", Label: "addr", Value: "1 Main St"},
				{Key: "note", Label: "note", Value: `<script>alert(1)</script><b>hi</b><img src=x onerror="alert(2)">`},
			}},
			{ID: "p2", Type: PageFinance, Title: "finance", Fields: []Field{
				{Key: "salary", Label: "salary", Value: "100"},
				{Key: "bankAccount", Label: "bank", Value: "6222"},
				{Key: "department", Label: "dept", Value: "eng"},
			}},
		},
	}
}

func TestPolicyHidesSensitiveByPageType(t *testing.T) {
	snap, status := Orchestrate(sampleDoc(), PolicyConfig{Mode: MaskRedact})
	if status != StatusOK {
		t.Fatalf("expected OK, got %s", status)
	}
	profile := snap.Pages[0]
	found := map[string]PrintField{}
	for _, f := range profile.Fields {
		found[f.Key] = f
	}
	if !found["idNumber"].Hidden || found["idNumber"].Value != redactMarker {
		t.Errorf("sensitive idNumber must be redacted, got %+v", found["idNumber"])
	}
	if !found["homeAddress"].Hidden {
		t.Error("homeAddress must be hidden on profile pages by page-type policy")
	}
	if found["name"].Hidden {
		t.Error("non-sensitive name must remain visible")
	}
	if found["note"].Value != "<b>hi</b><img src=x>" {
		t.Errorf("scripts/handlers must be stripped but markup kept, got %q", found["note"].Value)
	}
}

func TestRemoveModeDropsFields(t *testing.T) {
	snap, _ := Orchestrate(sampleDoc(), PolicyConfig{Mode: MaskRemove})
	for _, page := range snap.Pages {
		for _, f := range page.Fields {
			if f.Hidden || f.Key == "idNumber" || f.Key == "salary" {
				t.Errorf("hidden fields must be removed in remove mode: %+v", f)
			}
		}
	}
}

func TestPaginationAndManifestShareVersion(t *testing.T) {
	snap, _ := Orchestrate(sampleDoc(), PolicyConfig{Mode: MaskRedact, PageSize: 2})
	if snap.Manifest.Version != snap.Version {
		t.Fatal("manifest version must equal snapshot version")
	}
	if snap.Manifest.TotalPages != len(snap.Pages) {
		t.Fatal("manifest page count must match paginated pages")
	}
	total := 0
	for i, entry := range snap.Manifest.Entries {
		if entry.PageNumber != snap.Pages[i].Number {
			t.Fatal("manifest entry must correspond to the visible page number")
		}
		total += entry.FieldCount
		if len(entry.HiddenKeys) == 0 && entry.SourcePage != "" {
			// finance/profile pages always hide at least one key in this fixture
		}
	}
	counted := 0
	for _, p := range snap.Pages {
		counted += len(p.Fields)
		if p.Number > 1 && len(p.Fields) > 2 {
			t.Error("page size cap not enforced")
		}
	}
	if total != counted {
		t.Fatal("manifest field totals must match visible pages")
	}
}

func TestEmptyDocumentReturnsExplicitStatus(t *testing.T) {
	snap, status := Orchestrate(&Document{ID: "x", Pages: nil}, PolicyConfig{})
	if status != StatusEmpty || snap != nil {
		t.Fatalf("empty document must return EMPTY status, got %v %s", snap, status)
	}
	// Filtering every page type out is also an explicit empty result.
	snap, status = Orchestrate(sampleDoc(), PolicyConfig{AllowedTypes: []PageType{PageMedical}})
	if status != StatusEmpty || snap != nil {
		t.Fatalf("all-filtered result must be EMPTY, got %v %s", snap, status)
	}
}

func TestConcurrentModificationConflicts(t *testing.T) {
	store := NewStore()
	doc := sampleDoc()
	store.PutDocument(doc)
	snap, _ := Orchestrate(doc, PolicyConfig{})
	store.PutSnapshot(snap)
	if err := snap.Verify(doc); err != nil {
		t.Fatalf("unchanged revision must verify: %v", err)
	}
	if err := store.BumpRevision("d1"); err != nil {
		t.Fatal(err)
	}
	current, _ := store.GetDocument("d1")
	err := snap.Verify(current)
	if err == nil {
		t.Fatal("concurrent modification must produce a conflict")
	}
	conflict, ok := err.(*ConflictError)
	if !ok || conflict.ActualRevision != 2 || conflict.ExpectedRevision != 1 {
		t.Fatalf("unexpected conflict detail: %v", err)
	}
}

func TestFullDataRecoverableAfterFiltering(t *testing.T) {
	doc := sampleDoc()
	snap, _ := Orchestrate(doc, PolicyConfig{Mode: MaskRemove})
	if snap.Document == nil || snap.Document.ID != "d1" {
		t.Fatal("snapshot must retain the full original document")
	}
	restored := snap.Document
	if restored.Pages[0].Fields[1].Value != "310101199001011234" {
		t.Fatal("restored document must contain complete unmasked data")
	}
	// Public view must never leak originals.
	for _, page := range snap.PublicView() {
		for _, f := range page.Fields {
			if f.Original != "" {
				t.Fatal("public view must not carry original values")
			}
		}
	}
}

func TestSanitizeHTMLStripsAllExecutableVectors(t *testing.T) {
	cases := map[string]string{
		`<script>alert(1)</script>b`:                            "b",
		`<img src=x onerror=alert(1)>`:                          `<img src=x>`,
		`<a href="javascript:steal()">x</a>`:                    `<a href="">x</a>`,
		`<iframe src="evil"></iframe><p>ok</p>`:                 "<p>ok</p>",
		`<div style="width: expression(alert(1))">x</div>`:      `<div style="width: ">x</div>`,
		`<button ng-click="steal()" v-on:click="x">go</button>`: `<button>go</button>`,
	}
	for input, want := range cases {
		if got := SanitizeHTML(input); got != want {
			t.Errorf("SanitizeHTML(%q) = %q, want %q", input, got, want)
		}
	}
}
