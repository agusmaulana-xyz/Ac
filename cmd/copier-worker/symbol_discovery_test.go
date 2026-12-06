package main

import (
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"
)

func encodeUTF16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		b[i*2] = byte(v)
		b[i*2+1] = byte(v >> 8)
	}
	return b
}

func TestSymbolNamesHandlesSuffixesAlignmentsAndNoise(t *testing.T) {
	// 1. Even-aligned UTF-16LE with Copyright header + XAUUSDm
	even := append(encodeUTF16LE("Copyright 2000-2026 MetaQuotes Software Corp.\x00"), encodeUTF16LE("EURUSDm\x00XAUUSDm\x00")...)
	gold, other := symbolNames(even)
	if gold != "XAUUSDm" || other != "EURUSDm" {
		t.Fatalf("even UTF-16LE got gold=%q other=%q, want XAUUSDm / EURUSDm", gold, other)
	}

	// 2. Odd-aligned UTF-16LE (1-byte prefix shift) with XAUUSDm
	odd := append([]byte{0x01}, encodeUTF16LE("Copyright MetaQuotes\x00XAUUSDm\x00GBPUSDm\x00")...)
	gold, other = symbolNames(odd)
	if gold != "XAUUSDm" || other != "GBPUSDm" {
		t.Fatalf("odd UTF-16LE got gold=%q other=%q, want XAUUSDm / GBPUSDm", gold, other)
	}

	// 3. Raw ASCII symbols.sel with GOLDm and #BTCUSD and forbidden XAUUSD247
	ascii := []byte("Copyright MetaQuotes\x00XAUUSD247\x00#BTCUSD\x00GOLDm\x00")
	gold, other = symbolNames(ascii)
	if gold != "GOLDm" || other != "#BTCUSD" {
		t.Fatalf("ASCII got gold=%q other=%q, want GOLDm / #BTCUSD", gold, other)
	}

	// 4. Forex-only broker (no gold) with suffixed pairs
	forexOnly := []byte("Copyright 2000-2026 MetaQuotes\x00EURUSD.pro\x00USDJPY.pro\x00")
	gold, other = symbolNames(forexOnly)
	if gold != "" || other != "EURUSD.pro" {
		t.Fatalf("forex-only got gold=%q other=%q, want '' / EURUSD.pro", gold, other)
	}
}

func TestMarketWatchSymbolDiscoversAllBrokerLayouts(t *testing.T) {
	// Case A: symbols.sel (ASCII) containing XAUUSDm
	dirA := t.TempDir()
	symDir := filepath.Join(dirA, "bases", "Exness-MT5Real12", "symbols")
	if err := os.MkdirAll(symDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(symDir, "symbols.sel"), []byte("\x00\x00XAUUSDm\x00EURUSDm\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := marketWatchSymbol(dirA, 12345); got != "XAUUSDm" {
		t.Fatalf("symbols.sel got %q, want XAUUSDm", got)
	}

	// Case B: profile chart01.chr fallback
	dirB := t.TempDir()
	chrDir := filepath.Join(dirB, "profiles", "charts", "default")
	if err := os.MkdirAll(chrDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chrDir, "chart01.chr"), []byte("<chart>\r\nsymbol=XAUUSDc\r\nperiod=1\r\n</chart>\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := marketWatchSymbol(dirB, 12345); got != "XAUUSDc" {
		t.Fatalf("chart01.chr got %q, want XAUUSDc", got)
	}

	// Case C: exported algentra-broker-symbols.txt
	dirC := t.TempDir()
	filesDir := filepath.Join(dirC, "MQL5", "Files")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filesDir, "algentra-broker-symbols.txt"), []byte("EURUSDm\nXAUUSDm\n#BTCUSD\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := marketWatchSymbol(dirC, 12345); got != "XAUUSDm" {
		t.Fatalf("exported symbols got %q, want XAUUSDm", got)
	}
}

func TestPruneProbeBasesAndHasLoginSymbolData(t *testing.T) {
	dir := t.TempDir()
	exnessSym := filepath.Join(dir, "bases", "Exness-MT5Trial6", "symbols")
	hfmSym := filepath.Join(dir, "bases", "HFMarketsGlobal-Live", "symbols")
	if err := os.MkdirAll(exnessSym, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(hfmSym, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(exnessSym, "selected-111.dat"), []byte("XAUUSDm"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hfmSym, "symbols-222.dat"), []byte("XAUUSD"), 0o600); err != nil {
		t.Fatal(err)
	}

	if !hasLoginSymbolData(dir, "exness-mt5trial6", 111) {
		t.Fatal("expected hasLoginSymbolData true for Exness 111")
	}
	if hasLoginSymbolData(dir, "Exness-MT5Trial6", 222) {
		t.Fatal("expected hasLoginSymbolData false for mismatched login")
	}

	pruneProbeBases(dir, "HFMarketsGlobal-Live", false)
	if _, err := os.Stat(filepath.Join(dir, "bases", "Exness-MT5Trial6")); !os.IsNotExist(err) {
		t.Fatal("expected Exness bases dir to be pruned when probing HFM")
	}
	if !hasLoginSymbolData(dir, "HFMarketsGlobal-Live", 222) {
		t.Fatal("expected HFM bases dir to be kept")
	}

	pruneProbeBases(dir, "HFMarketsGlobal-Live", true)
	if _, err := os.Stat(filepath.Join(dir, "bases", "HFMarketsGlobal-Live")); !os.IsNotExist(err) {
		t.Fatal("expected all bases dirs to be pruned on clearAll=true")
	}
}

func TestBinaryNoiseRejectedAndMQL5ChartProfilePreferred(t *testing.T) {
	// Binary .dat containing random 3-byte ASCII garbage like "GaH" must never be returned.
	gold, other := symbolNames([]byte{0x00, 0x01, 'G', 'a', 'H', 0x00, 0xFF, 'x', 'Y', 'z', 0x00})
	if gold != "" || other != "" {
		t.Fatalf("binary noise must be ignored, got gold=%q other=%q", gold, other)
	}

	// MT5 saves default charts in MQL5\Profiles\Charts\Default\*.chr.
	dir := t.TempDir()
	symDir := filepath.Join(dir, "bases", "Headway-Demo", "symbols")
	chrDir := filepath.Join(dir, "MQL5", "Profiles", "Charts", "Default")
	if err := os.MkdirAll(symDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(chrDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(symDir, "selected-6632599.dat"), []byte("\x00\x01GaH\x00\x02zPq\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chrDir, "chart01.chr"), append([]byte{0xFF, 0xFE}, encodeUTF16LE("<chart>\r\nsymbol=EURUSD.hw\r\n</chart>\r\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := marketWatchSymbol(dir, 6632599); got != "EURUSD.hw" {
		t.Fatalf("marketWatchSymbol got %q, want EURUSD.hw", got)
	}
}
