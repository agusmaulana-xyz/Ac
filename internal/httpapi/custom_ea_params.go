package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxCustomEAParams     = 200
	maxCustomEAParamValue = 256
)

type customEAInputOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// customEAInput describes one tunable `input` declared by an uploaded .mq5 or discovered from .ex5.
type customEAInput struct {
	Name    string                `json:"name"`
	Type    string                `json:"type"`
	Default string                `json:"default"`
	Comment string                `json:"comment"`
	Group   string                `json:"group,omitempty"`
	Options []customEAInputOption `json:"options,omitempty"`
}

var (
	inputGroupDeclaration = regexp.MustCompile(`^\s*(?:input|sinput)\s+group\s+"([^"]*)"\s*;?\s*(?://.*)?$`)
	inputDeclaration      = regexp.MustCompile(`^\s*(?:input|sinput)\s+([A-Za-z_][A-Za-z0-9_]*)\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:=\s*(.*?))?\s*;\s*(?://\s*(.*))?$`)
	enumBlockPattern      = regexp.MustCompile(`(?s)\benum\s+([A-Za-z_][A-Za-z0-9_]*)\s*\{([^}]*)\}\s*;`)
	enumEntryPattern      = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)(?:\s*=\s*([+-]?\d+))?\s*,?\s*(?://\s*(.*))?$`)
	paramNamePattern      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
)

func builtinMQL5Enum(typeName string) ([]customEAInputOption, map[string]string) {
	switch typeName {
	case "bool":
		opts := []customEAInputOption{
			{Value: "true", Label: "true"},
			{Value: "false", Label: "false"},
		}
		return opts, map[string]string{"true": "true", "false": "false", "1": "true", "0": "false"}
	case "ENUM_TIMEFRAMES":
		entries := [][2]string{
			{"PERIOD_CURRENT", "0"}, {"PERIOD_M1", "1"}, {"PERIOD_M2", "2"}, {"PERIOD_M3", "3"},
			{"PERIOD_M4", "4"}, {"PERIOD_M5", "5"}, {"PERIOD_M6", "6"}, {"PERIOD_M10", "10"},
			{"PERIOD_M12", "12"}, {"PERIOD_M15", "15"}, {"PERIOD_M20", "20"}, {"PERIOD_M30", "30"},
			{"PERIOD_H1", "16385"}, {"PERIOD_H2", "16386"}, {"PERIOD_H3", "16387"}, {"PERIOD_H4", "16388"},
			{"PERIOD_H6", "16390"}, {"PERIOD_H8", "16392"}, {"PERIOD_H12", "16396"},
			{"PERIOD_D1", "16408"}, {"PERIOD_W1", "32769"}, {"PERIOD_MN1", "49153"},
		}
		opts := make([]customEAInputOption, 0, len(entries))
		byName := make(map[string]string, len(entries))
		for _, e := range entries {
			label := strings.TrimPrefix(e[0], "PERIOD_")
			if label == "CURRENT" {
				label = "Current"
			}
			opts = append(opts, customEAInputOption{Value: e[1], Label: label})
			byName[e[0]] = e[1]
		}
		return opts, byName
	case "ENUM_APPLIED_PRICE":
		entries := [][3]string{
			{"PRICE_CLOSE", "1", "Close price"},
			{"PRICE_OPEN", "2", "Open price"},
			{"PRICE_HIGH", "3", "High price"},
			{"PRICE_LOW", "4", "Low price"},
			{"PRICE_MEDIAN", "5", "Median price (HL/2)"},
			{"PRICE_TYPICAL", "6", "Typical price (HLC/3)"},
			{"PRICE_WEIGHTED", "7", "Weighted price (HLCC/4)"},
		}
		opts := make([]customEAInputOption, 0, len(entries))
		byName := make(map[string]string, len(entries))
		for _, e := range entries {
			opts = append(opts, customEAInputOption{Value: e[1], Label: e[2]})
			byName[e[0]] = e[1]
		}
		return opts, byName
	case "ENUM_MA_METHOD":
		entries := [][3]string{
			{"MODE_SMA", "0", "Simple (SMA)"},
			{"MODE_EMA", "1", "Exponential (EMA)"},
			{"MODE_SMMA", "2", "Smoothed (SMMA)"},
			{"MODE_LWMA", "3", "Linear Weighted (LWMA)"},
		}
		opts := make([]customEAInputOption, 0, len(entries))
		byName := make(map[string]string, len(entries))
		for _, e := range entries {
			opts = append(opts, customEAInputOption{Value: e[1], Label: e[2]})
			byName[e[0]] = e[1]
		}
		return opts, byName
	default:
		return nil, nil
	}
}

func parseMQ5Enums(text string) (map[string][]customEAInputOption, map[string]map[string]string) {
	optionsByEnum := make(map[string][]customEAInputOption)
	identToValByEnum := make(map[string]map[string]string)
	for _, block := range enumBlockPattern.FindAllStringSubmatch(text, -1) {
		enumName := block[1]
		body := block[2]
		opts := make([]customEAInputOption, 0)
		byIdent := make(map[string]string)
		nextVal := 0
		for _, rawLine := range strings.Split(body, "\n") {
			line := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
			if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") {
				continue
			}
			// Handle multiple entries on a single line without inline comments (e.g. "A=0, B=1").
			if !strings.Contains(line, "//") && strings.Contains(line, ",") {
				for _, part := range strings.Split(line, ",") {
					part = strings.TrimSpace(part)
					if part == "" {
						continue
					}
					if m := enumEntryPattern.FindStringSubmatch(part); m != nil {
						ident := m[1]
						if m[2] != "" {
							if parsed, err := strconv.Atoi(m[2]); err == nil {
								nextVal = parsed
							}
						}
						valStr := strconv.Itoa(nextVal)
						opts = append(opts, customEAInputOption{Value: valStr, Label: ident})
						byIdent[ident] = valStr
						nextVal++
					}
				}
				continue
			}
			m := enumEntryPattern.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			ident := m[1]
			if m[2] != "" {
				if parsed, err := strconv.Atoi(m[2]); err == nil {
					nextVal = parsed
				}
			}
			valStr := strconv.Itoa(nextVal)
			label := strings.TrimSpace(m[3])
			if label == "" {
				label = ident
			}
			opts = append(opts, customEAInputOption{Value: valStr, Label: label})
			byIdent[ident] = valStr
			nextVal++
		}
		if len(opts) > 0 {
			optionsByEnum[enumName] = opts
			identToValByEnum[enumName] = byIdent
		}
	}
	return optionsByEnum, identToValByEnum
}

func cleanGroupTitle(raw string) string {
	cleaned := strings.TrimSpace(strings.Trim(strings.TrimSpace(raw), "=-_*# "))
	if cleaned != "" {
		return cleaned
	}
	return strings.TrimSpace(raw)
}

func isVisualDividerInput(typeName, value string) bool {
	if typeName != "string" {
		return false
	}
	v := strings.TrimSpace(value)
	if len(v) < 6 {
		return false
	}
	return (strings.HasPrefix(v, "===") && strings.HasSuffix(v, "===")) ||
		(strings.HasPrefix(v, "---") && strings.HasSuffix(v, "---")) ||
		(strings.HasPrefix(v, "***") && strings.HasSuffix(v, "***"))
}

// parseMQ5Inputs lists the input variables of an .mq5 source, including enum
// options and bool choices so the web UI renders MT5-accurate dropdowns.
func parseMQ5Inputs(source []byte) []customEAInput {
	text := string(source)
	// UTF-16 sources (MetaEditor default on Windows) contain NUL bytes.
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\x00", "")
	enumOptions, enumIdents := parseMQ5Enums(text)
	inputs := make([]customEAInput, 0)
	seen := map[string]struct{}{}
	currentGroup := ""
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if gMatch := inputGroupDeclaration.FindStringSubmatch(line); gMatch != nil {
			currentGroup = cleanGroupTitle(gMatch[1])
			continue
		}
		match := inputDeclaration.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		typeName := match[1]
		name := match[2]
		if _, duplicate := seen[name]; duplicate || len(inputs) >= maxCustomEAParams {
			continue
		}
		value := strings.TrimSpace(match[3])
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = value[1 : len(value)-1]
		}
		if isVisualDividerInput(typeName, value) {
			currentGroup = cleanGroupTitle(value)
			continue
		}
		seen[name] = struct{}{}
		var opts []customEAInputOption
		var byIdent map[string]string
		if customOpts, ok := enumOptions[typeName]; ok {
			opts = customOpts
			byIdent = enumIdents[typeName]
		} else if builtOpts, builtIdents := builtinMQL5Enum(typeName); len(builtOpts) > 0 {
			opts = builtOpts
			byIdent = builtIdents
		}
		if byIdent != nil && value != "" {
			if mapped, ok := byIdent[value]; ok {
				value = mapped
			}
		}
		inputs = append(inputs, customEAInput{
			Name:    name,
			Type:    typeName,
			Default: value,
			Comment: strings.TrimSpace(match[4]),
			Group:   currentGroup,
			Options: opts,
		})
	}
	return inputs
}

func validCustomEAParams(params map[string]string, inputs []customEAInput) bool {
	if len(params) > maxCustomEAParams {
		return false
	}
	known := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		known[input.Name] = struct{}{}
	}
	for name, value := range params {
		if !paramNamePattern.MatchString(name) || len(value) > maxCustomEAParamValue || strings.ContainsAny(value, "\x00\r\n") {
			return false
		}
		if _, ok := known[name]; len(known) > 0 && !ok {
			return false
		}
	}
	return true
}

func decodeStoredParams(raw sql.NullString) map[string]string {
	params := map[string]string{}
	if raw.Valid && raw.String != "" {
		_ = json.Unmarshal([]byte(raw.String), &params)
	}
	return params
}

func (api clientMT5API) setCustomEAPaused(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	ownerID, ok := requireClient(ctx, api.pool, w, r)
	if !ok {
		return
	}
	accountID, err := strconv.ParseInt(r.PathValue("account_id"), 10, 64)
	if err != nil || accountID <= 0 {
		writeError(w, http.StatusNotFound, "Akun MT5 tidak ditemukan")
		return
	}
	var payload struct {
		Paused *bool `json:"paused"`
	}
	if err := decodeJSON(w, r, &payload, 8<<10); err != nil || payload.Paused == nil {
		writeError(w, http.StatusUnprocessableEntity, "Status pause tidak valid")
		return
	}
	result, err := api.pool.Exec(ctx, `UPDATE mt5_accounts SET custom_ea_paused=$3 WHERE id=$1 AND owner_id=$2 AND ea_mode='CUSTOM'`, accountID, ownerID, *payload.Paused)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Status pause tidak dapat disimpan")
		return
	}
	if result.RowsAffected() > 0 {
		// Ensure copy trading stays disabled while account uses Custom EA mode.
		_, _ = api.pool.Exec(ctx, `UPDATE managed_copy_profiles SET active=FALSE WHERE account_id=$1`, accountID)
	}
	if result.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "EA kustom belum dipasang pada akun ini")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "saved", "paused": *payload.Paused})
}

func (api clientMT5API) customEAParams(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	ownerID, ok := requireClient(ctx, api.pool, w, r)
	if !ok {
		return
	}
	accountID, err := strconv.ParseInt(r.PathValue("account_id"), 10, 64)
	if err != nil || accountID <= 0 {
		writeError(w, http.StatusNotFound, "Akun MT5 tidak ditemukan")
		return
	}
	var name, rawInputs, rawParams sql.NullString
	var eaData []byte
	var paused bool
	err = api.pool.QueryRow(ctx, `SELECT custom_ea_name,custom_ea_data,custom_ea_inputs,custom_ea_params,custom_ea_paused FROM mt5_accounts WHERE id=$1 AND owner_id=$2 AND ea_mode='CUSTOM'`, accountID, ownerID).Scan(&name, &eaData, &rawInputs, &rawParams, &paused)
	if err != nil {
		writeError(w, http.StatusNotFound, "EA kustom belum dipasang pada akun ini")
		return
	}
	inputs := []customEAInput{}
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(name.String)), ".mq5") && len(eaData) > 0 {
		inputs = parseMQ5Inputs(eaData)
	} else if rawInputs.Valid && rawInputs.String != "" {
		_ = json.Unmarshal([]byte(rawInputs.String), &inputs)
		for i := range inputs {
			if len(inputs[i].Options) == 0 {
				if builtOpts, _ := builtinMQL5Enum(inputs[i].Type); len(builtOpts) > 0 {
					inputs[i].Options = builtOpts
				}
			}
		}
	}
	params := decodeStoredParams(rawParams)

	if r.Method == http.MethodGet {
		keys := make([]string, 0, len(params))
		for key := range params {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		writeJSON(w, http.StatusOK, map[string]any{
			"custom_ea_name": name.String, "inputs": inputs, "params": params,
			// Compiled EAs expose no input list; users add parameters by name.
			"free_form": len(inputs) == 0, "paused": paused,
		})
		return
	}
	var payload struct {
		Params map[string]string `json:"params"`
		Inputs []customEAInput   `json:"inputs,omitempty"`
	}
	if err := decodeJSON(w, r, &payload, 256<<10); err != nil || payload.Params == nil || !validCustomEAParams(payload.Params, inputs) {
		writeError(w, http.StatusUnprocessableEntity, "Parameter EA tidak valid")
		return
	}
	encoded, err := json.Marshal(payload.Params)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "Parameter EA tidak valid")
		return
	}
	// If this is a compiled .ex5 whose input schema has not been discovered yet
	// and the client imported a .set preset, persist the parsed input schema so
	// future visits render typed & grouped controls immediately.
	var importedInputsJSON sql.NullString
	if len(inputs) == 0 && len(payload.Inputs) > 0 && len(payload.Inputs) <= maxCustomEAParams {
		clean := make([]customEAInput, 0, len(payload.Inputs))
		seen := map[string]struct{}{}
		for _, item := range payload.Inputs {
			if !paramNamePattern.MatchString(item.Name) || len(item.Default) > maxCustomEAParamValue || strings.ContainsAny(item.Default, "\x00\r\n") {
				continue
			}
			if _, dup := seen[item.Name]; dup {
				continue
			}
			seen[item.Name] = struct{}{}
			t := item.Type
			switch t {
			case "bool", "int", "double", "string":
			default:
				t = "string"
			}
			grp := strings.TrimSpace(item.Group)
			if len(grp) > 120 || strings.ContainsAny(grp, "\x00\r\n") {
				grp = ""
			}
			clean = append(clean, customEAInput{Name: item.Name, Type: t, Default: item.Default, Group: grp})
		}
		if len(clean) > 0 {
			if b, err := json.Marshal(clean); err == nil {
				importedInputsJSON = sql.NullString{String: string(b), Valid: true}
			}
		}
	}
	if importedInputsJSON.Valid {
		if _, err := api.pool.Exec(ctx, `UPDATE mt5_accounts SET custom_ea_params=$3, custom_ea_inputs=COALESCE(custom_ea_inputs, $4) WHERE id=$1 AND owner_id=$2 AND ea_mode='CUSTOM'`, accountID, ownerID, string(encoded), importedInputsJSON.String); err != nil {
			writeError(w, http.StatusServiceUnavailable, "Parameter EA tidak dapat disimpan")
			return
		}
	} else if _, err := api.pool.Exec(ctx, `UPDATE mt5_accounts SET custom_ea_params=$3 WHERE id=$1 AND owner_id=$2 AND ea_mode='CUSTOM'`, accountID, ownerID, string(encoded)); err != nil {
		writeError(w, http.StatusServiceUnavailable, "Parameter EA tidak dapat disimpan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "saved", "params": payload.Params})
}
