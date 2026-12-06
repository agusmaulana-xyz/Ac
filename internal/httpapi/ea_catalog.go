package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	dbstore "github.com/rnpproject/algentra-backend/internal/database"
)

type eaCatalogAPI struct {
	pool *dbstore.Pool
}

type eaCatalogItem struct {
	ID                   int64    `json:"id"`
	Slug                 string   `json:"slug"`
	Name                 string   `json:"name"`
	Tagline              string   `json:"tagline"`
	StrategyType         string   `json:"strategy_type"`
	Symbol               string   `json:"symbol"`
	Timeframe            string   `json:"timeframe"`
	RiskLevel            string   `json:"risk_level"`
	MinDeposit           string   `json:"min_deposit"`
	Description          string   `json:"description"`
	Highlights           []string `json:"highlights"`
	BacktestPeriod       string   `json:"backtest_period"`
	BacktestNetProfit    string   `json:"backtest_net_profit"`
	BacktestWinrate      string   `json:"backtest_winrate"`
	BacktestDrawdown     string   `json:"backtest_drawdown"`
	BacktestProfitFactor string   `json:"backtest_profit_factor"`
	BacktestTotalTrades  string   `json:"backtest_total_trades"`
	BacktestNotes        string   `json:"backtest_notes"`
	BacktestImage        string   `json:"backtest_image"`
	HasEAFile            bool     `json:"has_ea_file"`
	EAFileName           string   `json:"ea_file_name"`
	EADefaultParams      string   `json:"ea_default_params"`
	Badge                string   `json:"badge"`
	IsPublished          bool     `json:"is_published"`
	SortOrder            int      `json:"sort_order"`
	CreatedAt            string   `json:"created_at"`
	UpdatedAt            string   `json:"updated_at"`
}

type eaCatalogPayload struct {
	Name                 string   `json:"name"`
	Tagline              string   `json:"tagline"`
	StrategyType         string   `json:"strategy_type"`
	Symbol               string   `json:"symbol"`
	Timeframe            string   `json:"timeframe"`
	RiskLevel            string   `json:"risk_level"`
	MinDeposit           string   `json:"min_deposit"`
	Description          string   `json:"description"`
	Highlights           []string `json:"highlights"`
	BacktestPeriod       string   `json:"backtest_period"`
	BacktestNetProfit    string   `json:"backtest_net_profit"`
	BacktestWinrate      string   `json:"backtest_winrate"`
	BacktestDrawdown     string   `json:"backtest_drawdown"`
	BacktestProfitFactor string   `json:"backtest_profit_factor"`
	BacktestTotalTrades  string   `json:"backtest_total_trades"`
	BacktestNotes        string   `json:"backtest_notes"`
	BacktestImage        string   `json:"backtest_image"`
	EADefaultParams      string   `json:"ea_default_params"`
	Badge                string   `json:"badge"`
	IsPublished          *bool    `json:"is_published"`
	SortOrder            int      `json:"sort_order"`
}

var eaSlugNonAlpha = regexp.MustCompile(`[^a-z0-9]+`)

func (api eaCatalogAPI) register(mux *http.ServeMux) {
	for _, prefix := range []string{"/api", "/v1"} {
		mux.HandleFunc("GET "+prefix+"/public/ea-catalog", api.listPublic)
		mux.HandleFunc("GET "+prefix+"/admin/ea-catalog", api.listAdmin)
		mux.HandleFunc("POST "+prefix+"/admin/ea-catalog", api.create)
		mux.HandleFunc("PUT "+prefix+"/admin/ea-catalog/{id}", api.update)
		mux.HandleFunc("DELETE "+prefix+"/admin/ea-catalog/{id}", api.remove)
		mux.HandleFunc("POST "+prefix+"/admin/ea-catalog/{id}/file", api.uploadFile)
		mux.HandleFunc("DELETE "+prefix+"/admin/ea-catalog/{id}/file", api.removeFile)
	}
}

func (api eaCatalogAPI) listPublic(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	items, err := api.queryCatalog(ctx, true)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Catalog Expert Advisor tidak tersedia")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=15")
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (api eaCatalogAPI) listAdmin(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	items, err := api.queryCatalog(ctx, false)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Catalog Expert Advisor tidak tersedia")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (api eaCatalogAPI) queryCatalog(ctx context.Context, onlyPublished bool) ([]eaCatalogItem, error) {
	query := `
		SELECT
			id, slug, name, tagline, strategy_type, symbol, timeframe, risk_level, min_deposit,
			description, highlights, backtest_period, backtest_net_profit, backtest_winrate,
			backtest_drawdown, backtest_profit_factor, backtest_total_trades, backtest_notes,
			backtest_image, ea_file_name, CASE WHEN ea_file_data IS NOT NULL AND length(ea_file_data) > 0 THEN 1 ELSE 0 END,
			ea_default_params, badge, is_published, sort_order, created_at, updated_at
		FROM ea_catalog
	`
	if onlyPublished {
		query += ` WHERE is_published = 1`
	}
	query += ` ORDER BY sort_order ASC, id DESC`
	rows, err := api.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]eaCatalogItem, 0)
	for rows.Next() {
		item, err := scanEACatalogRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func scanEACatalogRow(scanner interface{ Scan(dest ...any) error }) (eaCatalogItem, error) {
	var item eaCatalogItem
	var highlightsRaw string
	var hasFileInt int
	var publishedInt int
	err := scanner.Scan(
		&item.ID, &item.Slug, &item.Name, &item.Tagline, &item.StrategyType, &item.Symbol,
		&item.Timeframe, &item.RiskLevel, &item.MinDeposit, &item.Description, &highlightsRaw,
		&item.BacktestPeriod, &item.BacktestNetProfit, &item.BacktestWinrate,
		&item.BacktestDrawdown, &item.BacktestProfitFactor, &item.BacktestTotalTrades,
		&item.BacktestNotes, &item.BacktestImage, &item.EAFileName, &hasFileInt,
		&item.EADefaultParams, &item.Badge, &publishedInt,
		&item.SortOrder, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return item, err
	}
	item.HasEAFile = hasFileInt != 0 && strings.TrimSpace(item.EAFileName) != ""
	item.IsPublished = publishedInt != 0
	item.Highlights = []string{}
	if strings.TrimSpace(highlightsRaw) != "" {
		var parsed []string
		if json.Unmarshal([]byte(highlightsRaw), &parsed) == nil {
			for _, h := range parsed {
				if trimmed := strings.TrimSpace(h); trimmed != "" {
					item.Highlights = append(item.Highlights, trimmed)
				}
			}
		}
	}
	return item, nil
}

func validateEACatalogPayload(p *eaCatalogPayload) ([]string, bool, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 160 {
		return nil, false, errors.New("Nama EA wajib diisi (maksimal 160 karakter)")
	}
	p.Tagline = strings.TrimSpace(p.Tagline)
	if utf8.RuneCountInString(p.Tagline) > 240 {
		return nil, false, errors.New("Tagline maksimal 240 karakter")
	}
	p.StrategyType = strings.TrimSpace(p.StrategyType)
	if p.StrategyType == "" {
		p.StrategyType = "Scalping"
	}
	if utf8.RuneCountInString(p.StrategyType) > 80 {
		return nil, false, errors.New("Jenis strategi maksimal 80 karakter")
	}
	p.Symbol = strings.ToUpper(strings.TrimSpace(p.Symbol))
	if p.Symbol == "" {
		p.Symbol = "XAUUSD"
	}
	if utf8.RuneCountInString(p.Symbol) > 64 {
		return nil, false, errors.New("Symbol maksimal 64 karakter")
	}
	p.Timeframe = strings.ToUpper(strings.TrimSpace(p.Timeframe))
	if p.Timeframe == "" {
		p.Timeframe = "M15"
	}
	if utf8.RuneCountInString(p.Timeframe) > 32 {
		return nil, false, errors.New("Timeframe maksimal 32 karakter")
	}
	p.RiskLevel = strings.ToUpper(strings.TrimSpace(p.RiskLevel))
	if p.RiskLevel == "" {
		p.RiskLevel = "MEDIUM"
	}
	if p.RiskLevel != "LOW" && p.RiskLevel != "MEDIUM" && p.RiskLevel != "HIGH" {
		return nil, false, errors.New("Tingkat risiko harus LOW, MEDIUM, atau HIGH")
	}
	p.MinDeposit = strings.TrimSpace(p.MinDeposit)
	if utf8.RuneCountInString(p.MinDeposit) > 64 {
		return nil, false, errors.New("Minimal deposit maksimal 64 karakter")
	}
	p.Description = strings.TrimSpace(p.Description)
	if utf8.RuneCountInString(p.Description) > 4000 {
		return nil, false, errors.New("Deskripsi EA maksimal 4000 karakter")
	}
	highlights := make([]string, 0, len(p.Highlights))
	for _, h := range p.Highlights {
		trimmed := strings.TrimSpace(h)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > 200 {
			return nil, false, errors.New("Setiap poin keunggulan maksimal 200 karakter")
		}
		highlights = append(highlights, trimmed)
		if len(highlights) >= 12 {
			break
		}
	}
	p.BacktestPeriod = strings.TrimSpace(p.BacktestPeriod)
	p.BacktestNetProfit = strings.TrimSpace(p.BacktestNetProfit)
	p.BacktestWinrate = strings.TrimSpace(p.BacktestWinrate)
	p.BacktestDrawdown = strings.TrimSpace(p.BacktestDrawdown)
	p.BacktestProfitFactor = strings.TrimSpace(p.BacktestProfitFactor)
	p.BacktestTotalTrades = strings.TrimSpace(p.BacktestTotalTrades)
	p.BacktestNotes = strings.TrimSpace(p.BacktestNotes)
	p.BacktestImage = strings.TrimSpace(p.BacktestImage)
	p.EADefaultParams = strings.TrimSpace(p.EADefaultParams)
	p.Badge = strings.TrimSpace(p.Badge)

	if p.EADefaultParams != "" {
		if len(p.EADefaultParams) > 16384 {
			return nil, false, errors.New("Preset parameter default EA terlalu besar (maksimal 16 KB)")
		}
		var parsedParams map[string]any
		if err := json.Unmarshal([]byte(p.EADefaultParams), &parsedParams); err != nil || parsedParams == nil {
			return nil, false, errors.New("Preset parameter default EA harus berupa JSON object valid (contoh: {\"Lots\":\"0.01\"})")
		}
		normalizedParams := make(map[string]string, len(parsedParams))
		for k, v := range parsedParams {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			normalizedParams[key] = fmt.Sprint(v)
		}
		if encoded, err := json.Marshal(normalizedParams); err == nil {
			p.EADefaultParams = string(encoded)
		}
	}

	if utf8.RuneCountInString(p.BacktestPeriod) > 120 ||
		utf8.RuneCountInString(p.BacktestNetProfit) > 64 ||
		utf8.RuneCountInString(p.BacktestWinrate) > 32 ||
		utf8.RuneCountInString(p.BacktestDrawdown) > 32 ||
		utf8.RuneCountInString(p.BacktestProfitFactor) > 32 ||
		utf8.RuneCountInString(p.BacktestTotalTrades) > 32 ||
		utf8.RuneCountInString(p.Badge) > 64 {
		return nil, false, errors.New("Salah satu field ringkasan backtest terlalu panjang")
	}
	if utf8.RuneCountInString(p.BacktestNotes) > 2000 {
		return nil, false, errors.New("Catatan backtest maksimal 2000 karakter")
	}
	if p.BacktestImage != "" {
		if len(p.BacktestImage) > 3*1024*1024 {
			return nil, false, errors.New("Gambar backtest terlalu besar (maksimal 2MB)")
		}
		lower := strings.ToLower(p.BacktestImage)
		validPrefix := strings.HasPrefix(lower, "data:image/png;base64,") ||
			strings.HasPrefix(lower, "data:image/jpeg;base64,") ||
			strings.HasPrefix(lower, "data:image/jpg;base64,") ||
			strings.HasPrefix(lower, "data:image/webp;base64,") ||
			strings.HasPrefix(lower, "data:image/gif;base64,") ||
			strings.HasPrefix(lower, "https://") ||
			strings.HasPrefix(lower, "http://") ||
			strings.HasPrefix(lower, "/")
		if !validPrefix {
			return nil, false, errors.New("Format gambar backtest tidak valid (gunakan upload gambar atau URL http/https)")
		}
	}
	isPublished := true
	if p.IsPublished != nil {
		isPublished = *p.IsPublished
	}
	return highlights, isPublished, nil
}

func makeEASlug(name string) string {
	slug := strings.ToLower(strings.TrimSpace(name))
	slug = eaSlugNonAlpha.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "expert-advisor"
	}
	if len(slug) > 90 {
		slug = strings.Trim(slug[:90], "-")
	}
	return slug
}

func (api eaCatalogAPI) uniqueSlug(ctx context.Context, name string, excludeID int64) (string, error) {
	base := makeEASlug(name)
	candidate := base
	for i := 1; i <= 50; i++ {
		var existingID int64
		err := api.pool.QueryRow(ctx, `SELECT id FROM ea_catalog WHERE slug = $1`, candidate).Scan(&existingID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && existingID == excludeID) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
		candidate = fmt.Sprintf("%s-%d", base, i+1)
	}
	return fmt.Sprintf("%s-%d", base, time.Now().Unix()), nil
}

func (api eaCatalogAPI) create(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	var payload eaCatalogPayload
	if err := decodeJSON(w, r, &payload, 4<<20); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "Body EA tidak valid")
		return
	}
	highlights, isPublished, err := validateEACatalogPayload(&payload)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	slug, err := api.uniqueSlug(ctx, payload.Name, 0)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Gagal menyiapkan slug EA")
		return
	}
	highlightsJSON, _ := json.Marshal(highlights)
	now := time.Now().UTC().Format(time.RFC3339)
	publishedInt := 0
	if isPublished {
		publishedInt = 1
	}
	var id int64
	err = api.pool.QueryRow(ctx, `
		INSERT INTO ea_catalog (
			slug, name, tagline, strategy_type, symbol, timeframe, risk_level, min_deposit,
			description, highlights, backtest_period, backtest_net_profit, backtest_winrate,
			backtest_drawdown, backtest_profit_factor, backtest_total_trades, backtest_notes,
			backtest_image, ea_default_params, badge, is_published, sort_order, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8,
			$9, $10, $11, $12, $13,
			$14, $15, $16, $17,
			$18, $19, $20, $21, $22, $23, $24
		) RETURNING id
	`,
		slug, payload.Name, payload.Tagline, payload.StrategyType, payload.Symbol, payload.Timeframe,
		payload.RiskLevel, payload.MinDeposit, payload.Description, string(highlightsJSON),
		payload.BacktestPeriod, payload.BacktestNetProfit, payload.BacktestWinrate,
		payload.BacktestDrawdown, payload.BacktestProfitFactor, payload.BacktestTotalTrades,
		payload.BacktestNotes, payload.BacktestImage, payload.EADefaultParams, payload.Badge, publishedInt,
		payload.SortOrder, now, now,
	).Scan(&id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Gagal menambahkan EA ke catalog")
		return
	}
	item, err := api.getByID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "created"})
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (api eaCatalogAPI) update(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "ID EA tidak valid")
		return
	}
	var payload eaCatalogPayload
	if err := decodeJSON(w, r, &payload, 4<<20); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "Body EA tidak valid")
		return
	}
	highlights, isPublished, err := validateEACatalogPayload(&payload)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if _, err := api.getByID(ctx, id); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "EA tidak ditemukan")
		return
	} else if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Catalog EA tidak tersedia")
		return
	}
	slug, err := api.uniqueSlug(ctx, payload.Name, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Gagal menyiapkan slug EA")
		return
	}
	highlightsJSON, _ := json.Marshal(highlights)
	now := time.Now().UTC().Format(time.RFC3339)
	publishedInt := 0
	if isPublished {
		publishedInt = 1
	}
	_, err = api.pool.Exec(ctx, `
		UPDATE ea_catalog SET
			slug = $1, name = $2, tagline = $3, strategy_type = $4, symbol = $5,
			timeframe = $6, risk_level = $7, min_deposit = $8, description = $9,
			highlights = $10, backtest_period = $11, backtest_net_profit = $12,
			backtest_winrate = $13, backtest_drawdown = $14, backtest_profit_factor = $15,
			backtest_total_trades = $16, backtest_notes = $17, backtest_image = $18,
			ea_default_params = $19, badge = $20, is_published = $21, sort_order = $22, updated_at = $23
		WHERE id = $24
	`,
		slug, payload.Name, payload.Tagline, payload.StrategyType, payload.Symbol,
		payload.Timeframe, payload.RiskLevel, payload.MinDeposit, payload.Description,
		string(highlightsJSON), payload.BacktestPeriod, payload.BacktestNetProfit,
		payload.BacktestWinrate, payload.BacktestDrawdown, payload.BacktestProfitFactor,
		payload.BacktestTotalTrades, payload.BacktestNotes, payload.BacktestImage,
		payload.EADefaultParams, payload.Badge, publishedInt, payload.SortOrder, now, id,
	)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Gagal memperbarui data EA")
		return
	}
	item, err := api.getByID(ctx, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Gagal membaca data EA terbaru")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (api eaCatalogAPI) remove(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "ID EA tidak valid")
		return
	}
	tag, err := api.pool.Exec(ctx, `DELETE FROM ea_catalog WHERE id = $1`, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Gagal menghapus EA")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "EA tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted", "id": id})
}

func (api eaCatalogAPI) uploadFile(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "ID EA tidak valid")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadedEABytes+(1<<20))
	if err := r.ParseMultipartForm(maxUploadedEABytes); err != nil {
		writeError(w, http.StatusBadRequest, "File EA tidak valid atau melebihi batas 10 MB")
		return
	}
	file, header, err := r.FormFile("ea")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Pilih file EA .ex5 atau .mq5")
		return
	}
	defer file.Close()
	name := filepath.Base(strings.ReplaceAll(header.Filename, `\`, "/"))
	ext := strings.ToLower(filepath.Ext(name))
	if len(name) < 5 || (ext != ".ex5" && ext != ".mq5") || strings.ContainsAny(name, "\r\n") {
		writeError(w, http.StatusUnprocessableEntity, "Format file EA harus .ex5 atau .mq5")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxUploadedEABytes+1))
	if err != nil || len(data) == 0 || len(data) > maxUploadedEABytes {
		writeError(w, http.StatusBadRequest, "File EA kosong, tidak dapat dibaca, atau melebihi batas 10 MB")
		return
	}
	inputsJSON := sql.NullString{}
	if ext == ".mq5" {
		if encoded, err := json.Marshal(parseMQ5Inputs(data)); err == nil {
			inputsJSON = sql.NullString{String: string(encoded), Valid: true}
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tag, err := api.pool.Exec(ctx, `
		UPDATE ea_catalog
		SET ea_file_name = $1, ea_file_data = $2, ea_file_inputs = $3, updated_at = $4
		WHERE id = $5
	`, name, data, inputsJSON, now, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Gagal menyimpan file EA")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "EA tidak ditemukan")
		return
	}
	item, err := api.getByID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": "uploaded", "ea_file_name": name, "has_ea_file": true})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (api eaCatalogAPI) removeFile(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusUnprocessableEntity, "ID EA tidak valid")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tag, err := api.pool.Exec(ctx, `
		UPDATE ea_catalog
		SET ea_file_name = '', ea_file_data = NULL, ea_file_inputs = NULL, updated_at = $1
		WHERE id = $2
	`, now, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Gagal menghapus file EA")
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "EA tidak ditemukan")
		return
	}
	item, err := api.getByID(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": "removed", "has_ea_file": false})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (api eaCatalogAPI) getByID(ctx context.Context, id int64) (eaCatalogItem, error) {
	row := api.pool.QueryRow(ctx, `
		SELECT
			id, slug, name, tagline, strategy_type, symbol, timeframe, risk_level, min_deposit,
			description, highlights, backtest_period, backtest_net_profit, backtest_winrate,
			backtest_drawdown, backtest_profit_factor, backtest_total_trades, backtest_notes,
			backtest_image, ea_file_name, CASE WHEN ea_file_data IS NOT NULL AND length(ea_file_data) > 0 THEN 1 ELSE 0 END,
			ea_default_params, badge, is_published, sort_order, created_at, updated_at
		FROM ea_catalog WHERE id = $1
	`, id)
	return scanEACatalogRow(row)
}
