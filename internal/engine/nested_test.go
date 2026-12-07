package engine

import "testing"

func TestNestedEachAndConditions(t *testing.T) {
	src := `{{each team in teams}}` +
		`{{ team.name }}:` +
		`{{each member in team.members}}` +
		`{{if member.active}}+{{ member.id }}{{else}}-{{ member.id }}{{endif}}` +
		`{{endeach}};` +
		`{{endeach}}`
	data := map[string]any{
		"teams": []any{
			map[string]any{
				"name": "core",
				"members": []any{
					map[string]any{"id": "a", "active": true},
					map[string]any{"id": "b", "active": false},
				},
			},
			map[string]any{
				"name": "ops",
				"members": []any{
					map[string]any{"id": "c", "active": true},
				},
			},
		},
	}
	out, err := Render(src, data, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := "core:+a-b;ops:+c;"
	if out != want {
		t.Fatalf("got %q want %q", out, want)
	}
}

func TestEachOnNonArrayIsRuntimeError(t *testing.T) {
	src := "{{each x in notArray}}{{ x }}{{endeach}}"
	_, err := Render(src, map[string]any{"notArray": "scalar"}, RenderOptions{})
	if err == nil {
		t.Fatal("expected runtime error for non-array each")
	}
	re, ok := err.(*Error)
	if !ok || re.Kind != "runtime" {
		t.Fatalf("expected located runtime error, got %v", err)
	}
}

func TestBooleanAndLogicalOperators(t *testing.T) {
	src := `{{if a && !b}}yes{{else}}no{{endif}}`
	out, err := Render(src, map[string]any{"a": true, "b": false}, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if out != "yes" {
		t.Fatalf("got %q want yes", out)
	}
}
