package httpapi

import (
	"reflect"
	"testing"
)

func TestValidateRRSettings(t *testing.T) {
	for _, mode := range []string{"PARTIAL", "TP_MAX", "FIXED_PIPS"} {
		got, err := validateSetting("rr_mode", mode)
		if err != nil {
			t.Fatalf("rr_mode %q should be valid, got error: %v", mode, err)
		}
		if got != mode {
			t.Fatalf("rr_mode got %v, want %q", got, mode)
		}
	}
	if _, err := validateSetting("rr_mode", "INVALID"); err == nil {
		t.Fatal("expected error for invalid rr_mode")
	}
	if got, err := validateSetting("rr_tp_pips", 100.0); err != nil || got != 100.0 {
		t.Fatalf("rr_tp_pips 100 failed: got=%v err=%v", got, err)
	}
	if got, err := validateSetting("rr_sl_pips", 50.0); err != nil || got != 50.0 {
		t.Fatalf("rr_sl_pips 50 failed: got=%v err=%v", got, err)
	}
	if _, err := validateSetting("rr_tp_pips", 0.0); err == nil {
		t.Fatal("expected error for rr_tp_pips = 0")
	}
	if _, err := validateSetting("rr_sl_pips", -10.0); err == nil {
		t.Fatal("expected error for negative rr_sl_pips")
	}
}

func TestSelectTargetsForRR(t *testing.T) {
	buy := "BUY"
	sell := "SELL"

	buyTargets := []float64{2650, 2655, 2660, 2665, 2670}
	if got := selectTargetsForRR(buyTargets, &buy, "TP_MAX"); !reflect.DeepEqual(got, []float64{2670}) {
		t.Fatalf("BUY TP_MAX got %v, want [2670]", got)
	}
	if got := selectTargetsForRR(buyTargets, &buy, "PARTIAL"); !reflect.DeepEqual(got, buyTargets) {
		t.Fatalf("BUY PARTIAL got %v, want %v", got, buyTargets)
	}

	sellTargets := []float64{2650, 2645, 2640, 2635, 2630}
	if got := selectTargetsForRR(sellTargets, &sell, "TP_MAX"); !reflect.DeepEqual(got, []float64{2630}) {
		t.Fatalf("SELL TP_MAX got %v, want [2630]", got)
	}
}
