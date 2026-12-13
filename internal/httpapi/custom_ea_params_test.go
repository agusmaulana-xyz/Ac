package httpapi

import "testing"

func TestParseMQ5InputsAndValidation(t *testing.T) {
	source := []byte("input double Lots = 0.10; // lot size\r\nsinput string Tag = \"abc\";\r\ninput group \"Risk Management\"\r\ninput int Magic=7;\r\nsinput group \"=== Trailing ===\";\r\ninput bool UseTrail = true;\r\n// input int Commented = 1;\r\n")
	inputs := parseMQ5Inputs(source)
	if len(inputs) != 4 || inputs[0].Name != "Lots" || inputs[0].Group != "" || inputs[0].Default != "0.10" || inputs[0].Comment != "lot size" || inputs[1].Default != "abc" || inputs[2].Name != "Magic" || inputs[2].Group != "Risk Management" || inputs[3].Name != "UseTrail" || inputs[3].Group != "=== Trailing ===" {
		t.Fatalf("unexpected inputs: %+v", inputs)
	}
	if !validCustomEAParams(map[string]string{"Lots": "0.2"}, inputs) {
		t.Fatal("known parameter rejected")
	}
	if validCustomEAParams(map[string]string{"Unknown": "1"}, inputs) || validCustomEAParams(map[string]string{"Lots": "1\n2"}, inputs) || validCustomEAParams(map[string]string{"bad name": "1"}, nil) {
		t.Fatal("invalid parameter accepted")
	}
	if !validCustomEAParams(map[string]string{"Anything": "1"}, nil) {
		t.Fatal("free-form parameter rejected for compiled EA")
	}
}

func TestParseMQ5EnumAndBoolOptions(t *testing.T) {
	source := []byte(`
enum ENUM_MODE_ENTRY {
   MODE_A = 0, // Pilihan A (Konservatif)
   MODE_B = 1, // Pilihan B (Agresif)
   MODE_C      // Pilihan C
};
input ENUM_MODE_ENTRY InpMode = MODE_B; // Mode Entry
input bool InpTrailing = true; // Aktifkan Trailing
input ENUM_TIMEFRAMES InpTF = PERIOD_M15; // Timeframe
`)
	inputs := parseMQ5Inputs(source)
	if len(inputs) != 3 {
		t.Fatalf("expected 3 inputs, got %d: %+v", len(inputs), inputs)
	}
	mode := inputs[0]
	if mode.Default != "1" || len(mode.Options) != 3 {
		t.Fatalf("unexpected enum input: %+v", mode)
	}
	if mode.Options[0].Value != "0" || mode.Options[0].Label != "Pilihan A (Konservatif)" {
		t.Fatalf("unexpected option[0]: %+v", mode.Options[0])
	}
	if mode.Options[2].Value != "2" || mode.Options[2].Label != "Pilihan C" {
		t.Fatalf("unexpected option[2]: %+v", mode.Options[2])
	}
	if inputs[1].Default != "true" || len(inputs[1].Options) != 2 {
		t.Fatalf("unexpected bool input: %+v", inputs[1])
	}
	if inputs[2].Default != "15" || len(inputs[2].Options) < 10 {
		t.Fatalf("unexpected timeframe input: %+v", inputs[2])
	}
}
