package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type iniSetting struct {
	key  string
	line string
}

// leanCommonSections enforces lightweight MT5 terminal settings in Config\common.ini
// so each portable terminal uses minimal RAM, CPU, and network bandwidth while
// keeping Algo Trading enabled.
var leanCommonSections = []struct {
	section  string
	settings []iniSetting
}{
	{
		section: "Common",
		settings: []iniSetting{
			{key: "newsenable", line: "NewsEnable=0"},
			{key: "keepprivate", line: "KeepPrivate=1"},
			{key: "proxyenable", line: "ProxyEnable=0"},
		},
	},
	{
		section: "Charts",
		settings: []iniSetting{
			{key: "maxbars", line: "MaxBars=5000"},
			{key: "savedeleted", line: "SaveDeleted=0"},
			{key: "printcolor", line: "PrintColor=0"},
		},
	},
	{
		section: "Events",
		settings: []iniSetting{
			{key: "enable", line: "Enable=0"},
		},
	},
	{
		section: "Experts",
		settings: []iniSetting{
			{key: "allowlivetrading", line: "AllowLiveTrading=1"},
			{key: "allowdllimport", line: "AllowDllImport=0"},
			{key: "enabled", line: "Enabled=1"},
			{key: "account", line: "Account=0"},
			{key: "profile", line: "Profile=0"},
		},
	},
	{
		section: "Objects",
		settings: []iniSetting{
			{key: "showpropertiesoncreate", line: "ShowPropertiesOnCreate=0"},
		},
	},
}

// stripUnusedMQL5Examples removes MT5's built-in sample scripts, indicators,
// services, libraries, example robots, sounds, help, and tester folders from a
// follower terminal so terminal64.exe does not waste CPU/RAM auto-compiling or
// loading unused components. MQL5\Include and Algentra experts are preserved.
func stripUnusedMQL5Examples(accountDir string) {
	for _, rel := range []string{
		filepath.Join("MQL5", "Scripts"),
		filepath.Join("MQL5", "Indicators"),
		filepath.Join("MQL5", "Services"),
		filepath.Join("MQL5", "Libraries"),
		filepath.Join("MQL5", "Shared Projects"),
		filepath.Join("MQL5", "Experts", "Examples"),
		filepath.Join("MQL5", "Experts", "Advisors"),
		filepath.Join("MQL5", "Experts", "Free Robots"),
		filepath.Join("MQL5", "Experts", "Market"),
		"Sounds",
		"Help",
		"Tester",
	} {
		_ = os.RemoveAll(filepath.Join(accountDir, rel))
	}
}

// applyLeanCommonINI updates Config\common.ini in-place (preserving UTF-8 /
// UTF-16LE / UTF-16BE encoding and unrelated broker/user sections) to enable
// Auto Trading and disable heavy MT5 features (News, Sounds/Events, unlimited
// chart history).
func applyLeanCommonINI(terminalDir string) error {
	path := filepath.Join(terminalDir, "Config", "common.ini")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	encoding, bom, text := "utf-8", []byte{}, string(raw)
	if bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		bom = raw[:3]
	}
	if len(raw) >= 2 && raw[0] == 0xff && raw[1] == 0xfe {
		encoding, bom, text = "utf-16le", raw[:2], decodeUTF16(raw[2:], binary.LittleEndian)
	}
	if len(raw) >= 2 && raw[0] == 0xfe && raw[1] == 0xff {
		encoding, bom, text = "utf-16be", raw[:2], decodeUTF16(raw[2:], binary.BigEndian)
	}
	text = strings.TrimPrefix(text, "\ufeff")
	newline := "\r\n"
	if len(raw) > 0 && !strings.Contains(text, "\r\n") && strings.Contains(text, "\n") {
		newline = "\n"
	}

	sectionByLower := make(map[string][]iniSetting, len(leanCommonSections))
	for _, s := range leanCommonSections {
		sectionByLower[strings.ToLower(s.section)] = s.settings
	}

	var lines []string
	if strings.TrimSpace(text) != "" {
		lines = strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	}

	var output []string
	seenSections := make(map[string]bool)
	currentSection := ""
	present := map[string]bool{}

	flushSection := func() {
		if currentSection == "" {
			return
		}
		if desired, ok := sectionByLower[currentSection]; ok {
			for _, item := range desired {
				if !present[item.key] {
					output = append(output, item.line)
				}
			}
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			flushSection()
			currentSection = strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			seenSections[currentSection] = true
			present = map[string]bool{}
			output = append(output, line)
			continue
		}
		if desired, ok := sectionByLower[currentSection]; ok && strings.Contains(trimmed, "=") && !strings.HasPrefix(trimmed, ";") && !strings.HasPrefix(trimmed, "#") {
			key, _, _ := strings.Cut(trimmed, "=")
			key = strings.ToLower(strings.TrimSpace(key))
			matched := false
			for _, item := range desired {
				if key == item.key {
					output = append(output, item.line)
					present[key] = true
					matched = true
					break
				}
			}
			if matched {
				continue
			}
		}
		output = append(output, line)
	}
	flushSection()

	for _, s := range leanCommonSections {
		lower := strings.ToLower(s.section)
		if seenSections[lower] {
			continue
		}
		if len(output) > 0 && strings.TrimSpace(output[len(output)-1]) != "" {
			output = append(output, "")
		}
		output = append(output, "["+s.section+"]")
		for _, item := range s.settings {
			output = append(output, item.line)
		}
	}

	// Trim trailing empty lines before adding a single final newline.
	for len(output) > 0 && strings.TrimSpace(output[len(output)-1]) == "" {
		output = output[:len(output)-1]
	}
	rendered := strings.Join(output, newline) + newline

	var encoded []byte
	switch encoding {
	case "utf-16le":
		encoded = encodeUTF16(rendered, binary.LittleEndian)
	case "utf-16be":
		encoded = encodeUTF16(rendered, binary.BigEndian)
	default:
		encoded = []byte(rendered)
	}
	encoded = append(bom, encoded...)
	if bytes.Equal(raw, encoded) {
		return nil
	}
	temp := path + ".algentra.tmp"
	if err := os.WriteFile(temp, encoded, 0o600); err != nil {
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}
