package store

import (
	"testing"

	"example.com/typoadapter/internal/config"
)

func TestResetScriptOnlyTouchesTarget(t *testing.T) {
	st := New()
	arabic := config.DefaultConfig()[config.Arabic]
	arabic.FontSizePx = 30
	st.ReplaceScript(config.Arabic, arabic)

	restored := st.ResetScript(config.Arabic)
	if restored.FontSizePx != config.DefaultConfig()[config.Arabic].FontSizePx {
		t.Fatal("reset did not restore the arabic default")
	}

	latin, _ := st.Script(config.Latin)
	if latin != config.DefaultConfig()[config.Latin] {
		t.Fatal("resetting arabic must not change latin config")
	}
}

func TestHealthToggle(t *testing.T) {
	st := New()
	if st.Health() != HealthOK {
		t.Fatal("seed state should be ok")
	}
	if !st.SetHealth(HealthDown) || st.Health() != HealthDown {
		t.Fatal("could not switch to down")
	}
	if st.SetHealth("maybe") {
		t.Fatal("invalid health state must be rejected")
	}
}

func TestConfigCloneIsIndependent(t *testing.T) {
	st := New()
	snapshot := st.Config()
	snapshot[config.Latin] = config.TypographyConfig{FontSizePx: 1, LineHeight: 1, ReadableWidthCh: 10}
	if entry, _ := st.Script(config.Latin); entry.FontSizePx == 1 {
		t.Fatal("mutating a snapshot must not mutate the store")
	}
}
