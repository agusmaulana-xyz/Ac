package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyLeanCommonINI_CreatesAndPreserves(t *testing.T) {
	dir := t.TempDir()
	if err := applyLeanCommonINI(dir); err != nil {
		t.Fatalf("applyLeanCommonINI fresh: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "Config", "common.ini"))
	if err != nil {
		t.Fatalf("read common.ini: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"[Common]", "NewsEnable=0", "KeepPrivate=1",
		"[Charts]", "MaxBars=5000", "SaveDeleted=0",
		"[Events]", "Enable=0",
		"[Experts]", "AllowLiveTrading=1", "Enabled=1",
		"[Objects]", "ShowPropertiesOnCreate=0",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("common.ini missing %q:\n%s", want, text)
		}
	}

	// Verify UTF-16LE preservation and unrelated section retention.
	existing := "[Common]\r\nLogin=12345\r\nNewsEnable=1\r\n\r\n[Charts]\r\nMaxBars=100000\r\n\r\n[CustomSection]\r\nFoo=Bar\r\n"
	utf16Bytes := append([]byte{0xFF, 0xFE}, encodeUTF16(existing, binary.LittleEndian)...)
	if err := os.WriteFile(filepath.Join(dir, "Config", "common.ini"), utf16Bytes, 0o600); err != nil {
		t.Fatalf("write utf16 common.ini: %v", err)
	}
	if err := applyLeanCommonINI(dir); err != nil {
		t.Fatalf("applyLeanCommonINI utf16: %v", err)
	}
	updated, err := os.ReadFile(filepath.Join(dir, "Config", "common.ini"))
	if err != nil {
		t.Fatalf("read updated utf16: %v", err)
	}
	if len(updated) < 2 || updated[0] != 0xFF || updated[1] != 0xFE {
		t.Fatalf("expected UTF-16LE BOM preserved")
	}
	decoded := decodeUTF16(updated[2:], binary.LittleEndian)
	for _, want := range []string{"Login=12345", "NewsEnable=0", "MaxBars=5000", "[CustomSection]", "Foo=Bar", "AllowLiveTrading=1"} {
		if !strings.Contains(decoded, want) {
			t.Fatalf("updated common.ini missing %q:\n%s", want, decoded)
		}
	}
	if strings.Contains(decoded, "NewsEnable=1") || strings.Contains(decoded, "MaxBars=100000") {
		t.Fatalf("old heavy values were not replaced:\n%s", decoded)
	}
}

func TestStripUnusedMQL5Examples_PreservesIncludeAndAlgentra(t *testing.T) {
	dir := t.TempDir()
	mustCreate := func(rel string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustCreate(filepath.Join("MQL5", "Indicators", "Free Indicators", "Donchian.mq5"))
	mustCreate(filepath.Join("MQL5", "Scripts", "Examples", "Test.mq5"))
	mustCreate(filepath.Join("MQL5", "Libraries", "Sample.mq5"))
	mustCreate(filepath.Join("Sounds", "alert.wav"))
	mustCreate(filepath.Join("MQL5", "Include", "Trade", "Trade.mqh"))
	mustCreate(filepath.Join("MQL5", "Experts", "MT5FollowerCopyEA.ex5"))
	mustCreate(filepath.Join("MQL5", "Experts", "Algentra", "MT5LoginProbe.ex5"))

	stripUnusedMQL5Examples(dir)

	for _, removed := range []string{
		filepath.Join("MQL5", "Indicators"),
		filepath.Join("MQL5", "Scripts"),
		filepath.Join("MQL5", "Libraries"),
		"Sounds",
	} {
		if _, err := os.Stat(filepath.Join(dir, removed)); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed", removed)
		}
	}
	for _, kept := range []string{
		filepath.Join("MQL5", "Include", "Trade", "Trade.mqh"),
		filepath.Join("MQL5", "Experts", "MT5FollowerCopyEA.ex5"),
		filepath.Join("MQL5", "Experts", "Algentra", "MT5LoginProbe.ex5"),
	} {
		if _, err := os.Stat(filepath.Join(dir, kept)); err != nil {
			t.Fatalf("expected %s to be preserved: %v", kept, err)
		}
	}
}
