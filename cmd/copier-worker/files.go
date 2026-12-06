package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
)

func isTerminalFileBusy(err error) bool {
	if os.IsPermission(err) {
		return true
	}
	if runtime.GOOS != "windows" {
		return false
	}
	var code syscall.Errno
	if !errors.As(err, &code) {
		return false
	}
	// Windows reports sharing and lock violations separately from access denied.
	return code == syscall.Errno(32) || code == syscall.Errno(33)
}

// clearSavedCharts removes charts MT5 restored from the saved profile. Each
// launch with a startup Symbol adds a chart to that profile, so stale ones
// (often for symbols the broker does not offer) pile up as extra windows.
func clearSavedCharts(terminalDir string) {
	dir := filepath.Join(terminalDir, "MQL5", "Profiles", "Charts", "Default")
	files, _ := filepath.Glob(filepath.Join(dir, "*.chr"))
	for _, f := range files {
		_ = os.Remove(f)
	}
}

func enableAutoTrading(terminalDir string) error {
	return applyLeanCommonINI(terminalDir)
}

func decodeUTF16(raw []byte, order binary.ByteOrder) string {
	if len(raw)%2 != 0 {
		raw = raw[:len(raw)-1]
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = order.Uint16(raw[i*2:])
	}
	return string(utf16.Decode(units))
}
func encodeUTF16(value string, order binary.ByteOrder) []byte {
	units := utf16.Encode([]rune(value))
	out := make([]byte, len(units)*2)
	for i, unit := range units {
		order.PutUint16(out[i*2:], unit)
	}
	return out
}

func copyTree(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil || !info.IsDir() {
		return errors.New("template MT5 tidak dapat dibaca")
	}
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		src := filepath.Join(source, entry.Name())
		dst := filepath.Join(destination, entry.Name())
		info, err := os.Stat(src)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if err := copyTree(src, dst); err != nil {
				return err
			}
			continue
		}
		if info.Mode().IsRegular() {
			if err := copyFile(src, dst); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		return err
	}
	info, err := input.Stat()
	if err != nil {
		return err
	}
	mode := info.Mode().Perm()
	if mode == 0 {
		mode = 0o600
	}
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

func removeWithin(root, target string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path cleanup berada di luar runtime")
	}
	if resolvedRoot, e := filepath.EvalSymlinks(rootAbs); e == nil {
		rootAbs = resolvedRoot
	}
	if resolvedTarget, e := filepath.EvalSymlinks(targetAbs); e == nil {
		rel, err = filepath.Rel(rootAbs, resolvedTarget)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("path cleanup symlink berada di luar runtime")
		}
	}
	return nil
}
