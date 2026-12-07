package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

var symbolTokenPattern = regexp.MustCompile(`[A-Za-z0-9._#@+\-]{3,32}`)

// pruneProbeBases removes cached broker bases folders in the shared warm _probe
// terminal that belong to other broker servers (or all servers when clearAll is
// true), preventing another broker's symbols from contaminating symbol discovery
// while preserving Config\terminal.ini and Config\servers.dat.
func pruneProbeBases(probeDir, server string, clearAll bool) {
	basesDir := filepath.Join(probeDir, "bases")
	entries, err := os.ReadDir(basesDir)
	if err != nil {
		return
	}
	want := strings.TrimSpace(server)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !clearAll && want != "" && strings.EqualFold(name, want) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(basesDir, name))
	}
}

// hasLoginSymbolData reports whether terminalDir already holds synced symbol
// files specifically for (server, login).
func hasLoginSymbolData(terminalDir, server string, login int64) bool {
	if terminalDir == "" || strings.TrimSpace(server) == "" || login <= 0 {
		return false
	}
	basesDir := filepath.Join(terminalDir, "bases")
	entries, err := os.ReadDir(basesDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.EqualFold(entry.Name(), strings.TrimSpace(server)) {
			continue
		}
		symDir := filepath.Join(basesDir, entry.Name(), "symbols")
		for _, file := range []string{
			fmt.Sprintf("selected-%d.dat", login),
			fmt.Sprintf("symbols-%d.dat", login),
		} {
			if info, err := os.Stat(filepath.Join(symDir, file)); err == nil && !info.IsDir() && info.Size() > 0 {
				return true
			}
		}
	}
	return false
}

func forbiddenStartupSymbol(symbol string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(symbol)), "XAUUSD247")
}

// knownAccountSymbol returns a symbol that the broker has already served to
// this account. A chart opened on a symbol the account does not have is dead
// and never runs the attached Expert, so the startup symbol must come from the
// account itself: the gold symbol confirmed by an earlier login, else the
// terminal's saved Market Watch list for this login.
func (w *worker) knownAccountSymbol(accountID, login int64, accountDir string) string {
	path := filepath.Join(w.cfg.runtimeDir, "states", fmt.Sprintf("%d.gold-symbol", accountID))
	if raw, err := os.ReadFile(path); err == nil {
		if symbol := strings.TrimSpace(string(raw)); symbol != "" && !forbiddenStartupSymbol(symbol) && !strings.ContainsAny(symbol, "\r\n,=") {
			return symbol
		}
	}
	return marketWatchSymbol(accountDir, login)
}

// marketWatchSymbol chooses a symbol from the account's saved watch list or
// broker symbol catalog when quotes are unavailable (for example, market close).
func marketWatchSymbol(accountDir string, login int64) string {
	var gold, other string
	tickDirs, _ := filepath.Glob(filepath.Join(accountDir, "bases", "*", "ticks", "*"))
	for _, dir := range tickDirs {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		name := filepath.Base(dir)
		if !symbolTokenPattern.MatchString(name) || symbolTokenPattern.FindString(name) != name || forbiddenStartupSymbol(name) {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(name), "XAUUSD") {
			if gold == "" || len(name) < len(gold) {
				gold = name
			}
		} else if other == "" {
			other = name
		}
	}
	if gold != "" {
		return gold
	}
	if symbol := exportedBrokerSymbol(accountDir); symbol != "" {
		return symbol
	}
	if symbol := profileChartSymbol(accountDir); symbol != "" {
		return symbol
	}
	if symbol := historicalSymbol(accountDir); symbol != "" {
		return symbol
	}
	if symbol := selectedSymbol(accountDir, login); symbol != "" {
		return symbol
	}
	if symbol := brokerCatalogSymbol(accountDir); symbol != "" {
		return symbol
	}
	return other
}

func exportedBrokerSymbol(accountDir string) string {
	symbols := readBrokerSymbolsFile(accountDir)
	if len(symbols) == 0 {
		return ""
	}
	var gold, preferred, other string
	for _, sym := range symbols {
		if forbiddenStartupSymbol(sym) || isHeaderNoiseSymbol(sym) {
			continue
		}
		if isGoldSymbolName(sym) {
			if gold == "" || len(sym) < len(gold) {
				gold = sym
			}
		} else if isCommonStartupSymbol(sym) {
			if preferred == "" {
				preferred = sym
			}
		} else if other == "" {
			other = sym
		}
	}
	if gold != "" {
		return gold
	}
	if preferred != "" {
		return preferred
	}
	return other
}

func profileChartSymbol(accountDir string) string {
	patterns := []string{
		filepath.Join(accountDir, "MQL5", "Profiles", "Charts", "*", "*.chr"),
		filepath.Join(accountDir, "profiles", "charts", "*", "*.chr"),
	}
	var gold, preferred, other string
	for _, pattern := range patterns {
		files, _ := filepath.Glob(pattern)
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			text := decodePossibleUTF16(data)
			for _, line := range strings.Split(text, "\n") {
				line = strings.TrimSpace(strings.TrimRight(line, "\r"))
				if !strings.HasPrefix(strings.ToLower(line), "symbol=") {
					continue
				}
				sym := strings.TrimSpace(line[len("symbol="):])
				if sym == "" || forbiddenStartupSymbol(sym) || isHeaderNoiseSymbol(sym) {
					continue
				}
				if isGoldSymbolName(sym) {
					if gold == "" || len(sym) < len(gold) {
						gold = sym
					}
				} else if isCommonStartupSymbol(sym) {
					if preferred == "" {
						preferred = sym
					}
				} else if other == "" {
					other = sym
				}
			}
		}
	}
	if gold != "" {
		return gold
	}
	if preferred != "" {
		return preferred
	}
	return other
}

func decodePossibleUTF16(data []byte) string {
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		units := make([]uint16, 0, (len(data)-2)/2)
		for i := 2; i+1 < len(data); i += 2 {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		}
		return string(utf16.Decode(units))
	}
	return strings.ReplaceAll(string(data), "\x00", "")
}

func isGoldSymbolName(symbol string) bool {
	upper := strings.ToUpper(strings.TrimLeft(strings.TrimSpace(symbol), "#._"))
	if strings.HasPrefix(upper, "XAUUSD247") {
		return false
	}
	if strings.HasPrefix(upper, "XAUUSD") || strings.HasPrefix(upper, "XAU/USD") {
		return true
	}
	if upper == "GOLD" || strings.HasPrefix(upper, "GOLD.") || strings.HasPrefix(upper, "GOLD_") ||
		(strings.HasPrefix(upper, "GOLD") && len(upper) <= 7) {
		return true
	}
	return false
}

// history contains per-symbol directories even while the broker sends no live
// ticks, so it is another valid source for the chart symbol at market close.
func historicalSymbol(accountDir string) string {
	dirs, _ := filepath.Glob(filepath.Join(accountDir, "bases", "*", "history", "*"))
	var gold, preferred, other string
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		name := filepath.Base(dir)
		if symbolTokenPattern.FindString(name) != name || forbiddenStartupSymbol(name) {
			continue
		}
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "XAUUSD") {
			if gold == "" || len(name) < len(gold) {
				gold = name
			}
		} else if isCommonStartupSymbol(name) {
			if preferred == "" {
				preferred = name
			}
		} else if other == "" {
			other = name
		}
	}
	if gold != "" {
		return gold
	}
	if preferred != "" {
		return preferred
	}
	return other
}

func isHeaderNoiseSymbol(token string) bool {
	upper := strings.ToUpper(strings.Trim(token, "."))
	switch upper {
	case "COPYRIGHT", "METAQUOTES", "SOFTWARE", "CORP", "LTD", "INC", "LIMITED",
		"SYMBOLS", "SYMBOL", "SELECTED", "HISTORY", "TICKS", "FOREX", "METALS",
		"CRYPTO", "INDICES", "SHARES", "ENERGIES", "COMMODITIES", "STOCKS",
		"FUTURES", "BONDS", "CFDS", "MAJOR", "MAJORS", "MINORS", "EXOTICS",
		"DEFAULT", "CUSTOM", "MARKET", "WATCH", "TERMINAL", "BROKER", "SERVER",
		"DEMO", "LIVE", "REAL", "STANDARD", "MICRO", "CENT", "PRO", "ZERO":
		return true
	}
	// Reject year ranges like "2000-2026" or pure numbers/punctuation.
	hasLetter := false
	for _, r := range upper {
		if r >= 'A' && r <= 'Z' {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return true
	}
	return false
}

func symbolNames(data []byte) (gold, other string) {
	if len(data) < 4 {
		return "", ""
	}
	preferred := ""
	considerText := func(text string) {
		for _, token := range symbolTokenPattern.FindAllString(text, -1) {
			if len(token) > 16 || forbiddenStartupSymbol(token) || isHeaderNoiseSymbol(token) {
				continue
			}
			if !symbolTokenPattern.MatchString(token) || symbolTokenPattern.FindString(token) != token {
				continue
			}
			// Binary .dat files contain random 3-byte ASCII runs (e.g. "GaH") in
			// headers/compressed structs; only accept known instrument prefixes
			// (with any broker prefix/suffix) from raw binary scans.
			if isGoldSymbolName(token) {
				if gold == "" || len(token) < len(gold) {
					gold = token
				}
			} else if isCommonStartupSymbol(token) {
				if preferred == "" || len(token) < len(preferred) {
					preferred = token
				}
			}
		}
	}
	// Scan both even-aligned and odd-aligned UTF-16LE (MT5 binary structs can start
	// strings on either alignment) plus raw ASCII runs (used in symbols.sel/raw).
	for _, start := range []int{0, 1} {
		if len(data) <= start+2 {
			continue
		}
		units := make([]uint16, 0, (len(data)-start)/2)
		for i := start; i+1 < len(data); i += 2 {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		}
		considerText(string(utf16.Decode(units)))
	}
	var asciiBuf strings.Builder
	asciiBuf.Grow(len(data))
	for _, b := range data {
		if b >= 0x20 && b <= 0x7E {
			asciiBuf.WriteByte(b)
		} else {
			asciiBuf.WriteByte(' ')
		}
	}
	considerText(asciiBuf.String())
	return gold, preferred
}

func isCommonStartupSymbol(symbol string) bool {
	upper := strings.ToUpper(strings.TrimLeft(strings.TrimSpace(symbol), "#._"))
	for _, base := range []string{
		"EURUSD", "GBPUSD", "USDJPY", "USDCHF", "AUDUSD", "NZDUSD", "USDCAD",
		"EURJPY", "GBPJPY", "EURGBP", "XAGUSD", "BTCUSD", "ETHUSD", "US30", "US500",
		"NAS100", "USTEC", "GER40", "UK100", "JP225", "USOIL", "WTI",
	} {
		if strings.HasPrefix(upper, base) {
			return true
		}
	}
	return false
}

func selectedSymbol(accountDir string, login int64) string {
	patterns := []string{
		filepath.Join(accountDir, "bases", "*", "symbols", fmt.Sprintf("selected-%d.dat", login)),
		filepath.Join(accountDir, "bases", "*", "symbols", "selected-*.dat"),
		filepath.Join(accountDir, "bases", "*", "symbols", "symbols.sel"),
	}
	var fallback string
	for _, pattern := range patterns {
		files, _ := filepath.Glob(pattern)
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			gold, other := symbolNames(data)
			if gold != "" {
				return gold
			}
			if fallback == "" {
				fallback = other
			}
		}
	}
	return fallback
}

// brokerCatalogSymbol scans MT5's broker symbol catalog files (symbols-*.dat,
// symbols.sel, symbols.raw) which are populated on sync even when markets are closed.
func brokerCatalogSymbol(accountDir string) string {
	patterns := []string{
		filepath.Join(accountDir, "bases", "*", "symbols", "symbols-*.dat"),
		filepath.Join(accountDir, "bases", "*", "symbols", "symbols.sel"),
		filepath.Join(accountDir, "bases", "*", "symbols", "symbols.raw"),
		filepath.Join(accountDir, "bases", "*", "symbols", "*.dat"),
	}
	var gold, other string
	seen := make(map[string]struct{})
	for _, pattern := range patterns {
		files, _ := filepath.Glob(pattern)
		for _, file := range files {
			if _, ok := seen[file]; ok {
				continue
			}
			seen[file] = struct{}{}
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			candidateGold, candidateOther := symbolNames(data)
			if candidateGold != "" && (gold == "" || len(candidateGold) < len(gold)) {
				gold = candidateGold
			}
			if other == "" && candidateOther != "" {
				other = candidateOther
			}
		}
	}
	if gold != "" {
		return gold
	}
	return other
}

func execTerminal(terminal, dir, iniPath string, env []string) (*exec.Cmd, <-chan struct{}) {
	cmd := exec.Command(terminal, "/portable", "/skipupdate", "/config:"+iniPath)
	cmd.Dir = dir
	cmd.Env = env
	prepareChild(cmd)
	if err := cmd.Start(); err != nil {
		return nil, nil
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	return cmd, done
}

// bootstrapAccountSymbols starts the terminal with only a login (no Expert and
// no chart symbol), waits for the broker to authorize and sync, then closes it
// normally. MT5 only saves the Market Watch list (selected-<login>.dat) and the
// quoted symbol folders on a normal close, never when the process is killed.
func (w *worker) bootstrapAccountSymbols(terminal, accountDir, iniPath string, login int64) (string, string) {
	offsets := logOffsets(accountDir)
	cmd, done := execTerminal(terminal, accountDir, iniPath, w.cleanEnvironment(false))
	if cmd == nil {
		return "", ""
	}
	go manageMT5Charts(uint32(cmd.Process.Pid), done, false)
	defer w.killTerminalsIn(accountDir)
	deadline := time.After(60 * time.Second)
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-w.stop:
			return "", ""
		case <-done:
			_, failure := scanAuthLog(accountDir, offsets, login)
			return marketWatchSymbol(accountDir, login), failure
		case <-deadline:
			_, failure := scanAuthLog(accountDir, offsets, login)
			return marketWatchSymbol(accountDir, login), failure
		case <-tick.C:
			authorized, failure := scanAuthLog(accountDir, offsets, login)
			if failure != "" {
				return "", failure
			}
			if !authorized {
				continue
			}
			// Wait until MT5 finishes "terminal synchronized" (even on accounts with
			// large deal history) or broker symbol files appear on disk.
			syncDeadline := time.Now().Add(45 * time.Second)
			for time.Now().Before(syncDeadline) &&
				!scanTerminalSynchronized(accountDir, offsets, login) &&
				marketWatchSymbol(accountDir, login) == "" {
				select {
				case <-w.stop:
					return "", ""
				case <-done:
					return marketWatchSymbol(accountDir, login), ""
				case <-time.After(300 * time.Millisecond):
				}
			}
			// Brief settle so MT5 flushes selected-<login>.dat & symbols-<login>.dat cleanly on close.
			time.Sleep(1500 * time.Millisecond)
			requestMT5Close(uint32(cmd.Process.Pid))
			select {
			case <-done:
			case <-time.After(12 * time.Second):
			}
			return marketWatchSymbol(accountDir, login), ""
		}
	}
}
