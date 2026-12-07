package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	dbstore "github.com/rnpproject/algentra-backend/internal/database"
)

type redeemCodesAPI struct {
	pool *dbstore.Pool
}

var (
	redeemCodePattern  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{3,47}$`)
	redeemLoginPattern = regexp.MustCompile(`^[0-9]{1,32}$`)
)

func (api redeemCodesAPI) register(mux *http.ServeMux) {
	for _, prefix := range []string{"/api/admin", "/v1/admin"} {
		mux.HandleFunc("GET "+prefix+"/redeem-codes", api.adminList)
		mux.HandleFunc("POST "+prefix+"/redeem-codes", api.adminCreate)
		mux.HandleFunc("PUT "+prefix+"/redeem-codes/{id}", api.adminUpdate)
		mux.HandleFunc("DELETE "+prefix+"/redeem-codes/{id}", api.adminDelete)
	}
	for _, prefix := range []string{"/api/mt5", "/v1/mt5"} {
		mux.HandleFunc("POST "+prefix+"/redeem", api.clientRedeem)
	}
}

func generateRedeemCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	part1 := make([]byte, 4)
	part2 := make([]byte, 4)
	for i := 0; i < 4; i++ {
		part1[i] = alphabet[int(raw[i])%len(alphabet)]
		part2[i] = alphabet[int(raw[i+4])%len(alphabet)]
	}
	return "ALG-" + string(part1) + "-" + string(part2), nil
}

func normalizeRedeemCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func (api redeemCodesAPI) adminList(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	rows, err := api.pool.Query(ctx, `
		SELECT id, code, plan, rental_days, max_uses, used_count, expires_at, active, note, created_at
		FROM redeem_codes
		ORDER BY id DESC
		LIMIT 200
	`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Daftar kode redeem tidak dapat dimuat")
		return
	}
	defer rows.Close()

	now := time.Now().UTC()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var code, plan, note, createdAt string
		var rentalDays, maxUses, usedCount int
		var expiresAt sql.NullString
		var active bool
		if err := rows.Scan(&id, &code, &plan, &rentalDays, &maxUses, &usedCount, &expiresAt, &active, &note, &createdAt); err != nil {
			writeError(w, http.StatusServiceUnavailable, "Daftar kode redeem tidak dapat dibaca")
			return
		}
		expired := false
		var expiresAtOut any
		if expiresAt.Valid && strings.TrimSpace(expiresAt.String) != "" {
			expiresAtOut = expiresAt.String
			if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(expiresAt.String)); err == nil && now.After(parsed) {
				expired = true
			}
		}
		items = append(items, map[string]any{
			"id":          id,
			"code":        code,
			"plan":        plan,
			"rental_days": rentalDays,
			"max_uses":    maxUses,
			"used_count":  usedCount,
			"expires_at":  expiresAtOut,
			"expired":     expired,
			"exhausted":   usedCount >= maxUses,
			"active":      active,
			"note":        note,
			"created_at":  createdAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (api redeemCodesAPI) adminCreate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	var payload struct {
		Code       string `json:"code"`
		RentalDays int    `json:"rental_days"`
		MaxUses    int    `json:"max_uses"`
		ExpiresAt  string `json:"expires_at"`
		Note       string `json:"note"`
	}
	if err := decodeJSON(w, r, &payload, 16<<10); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "Data kode redeem tidak valid")
		return
	}
	code := normalizeRedeemCode(payload.Code)
	if code == "" {
		generated, err := generateRedeemCode()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Kode redeem tidak dapat dibuat")
			return
		}
		code = generated
	}
	if !redeemCodePattern.MatchString(code) {
		writeError(w, http.StatusUnprocessableEntity, "Kode redeem harus 4–48 karakter (huruf kapital, angka, - atau _)")
		return
	}
	rentalDays := payload.RentalDays
	if rentalDays == 0 {
		rentalDays = 30
	}
	if rentalDays < 1 || rentalDays > 3650 {
		writeError(w, http.StatusUnprocessableEntity, "Durasi sewa gratis harus antara 1 sampai 3650 hari")
		return
	}
	maxUses := payload.MaxUses
	if maxUses == 0 {
		maxUses = 1
	}
	if maxUses < 1 || maxUses > 100000 {
		writeError(w, http.StatusUnprocessableEntity, "Batas pemakaian harus antara 1 sampai 100000")
		return
	}
	var expiresVal any
	if trimmed := strings.TrimSpace(payload.ExpiresAt); trimmed != "" {
		parsed, err := parseFlexibleExpiry(trimmed)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "Format tanggal kedaluwarsa tidak valid (gunakan YYYY-MM-DD)")
			return
		}
		expiresVal = parsed.UTC().Format(time.RFC3339)
	}
	note := strings.TrimSpace(payload.Note)
	if len([]rune(note)) > 240 {
		note = string([]rune(note)[:240])
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var id int64
	err := api.pool.QueryRow(ctx, `
		INSERT INTO redeem_codes (code, plan, rental_days, max_uses, used_count, expires_at, active, note, created_at)
		VALUES ($1, 'RENTAL', $2, $3, 0, $4, 1, $5, $6)
		RETURNING id
	`, code, rentalDays, maxUses, expiresVal, note, now).Scan(&id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeError(w, http.StatusConflict, "Kode redeem tersebut sudah digunakan. Pilih kode lain.")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "Kode redeem tidak dapat disimpan")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"status":      "created",
		"id":          id,
		"code":        code,
		"plan":        "RENTAL",
		"rental_days": rentalDays,
		"max_uses":    maxUses,
		"used_count":  0,
		"expires_at":  expiresVal,
		"active":      true,
		"note":        note,
		"created_at":  now,
	})
}

func parseFlexibleExpiry(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		// End of day UTC+7 (23:59:59 WIB)
		wib := time.FixedZone("WIB", 7*3600)
		return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, wib), nil
	}
	return time.Time{}, errors.New("invalid expiry")
}

func (api redeemCodesAPI) adminUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "Kode redeem tidak ditemukan")
		return
	}
	var payload struct {
		Active  *bool   `json:"active"`
		MaxUses *int    `json:"max_uses"`
		Note    *string `json:"note"`
	}
	if err := decodeJSON(w, r, &payload, 16<<10); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "Payload tidak valid")
		return
	}
	var currentActive bool
	var currentMaxUses int
	var currentNote string
	err = api.pool.QueryRow(ctx, `SELECT active, max_uses, note FROM redeem_codes WHERE id = $1`, id).Scan(&currentActive, &currentMaxUses, &currentNote)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Kode redeem tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Kode redeem tidak dapat dibaca")
		return
	}
	if payload.Active != nil {
		currentActive = *payload.Active
	}
	if payload.MaxUses != nil {
		if *payload.MaxUses < 1 || *payload.MaxUses > 100000 {
			writeError(w, http.StatusUnprocessableEntity, "Batas pemakaian tidak valid")
			return
		}
		currentMaxUses = *payload.MaxUses
	}
	if payload.Note != nil {
		n := strings.TrimSpace(*payload.Note)
		if len([]rune(n)) > 240 {
			n = string([]rune(n)[:240])
		}
		currentNote = n
	}
	if _, err := api.pool.Exec(ctx, `UPDATE redeem_codes SET active = $2, max_uses = $3, note = $4 WHERE id = $1`, id, currentActive, currentMaxUses, currentNote); err != nil {
		writeError(w, http.StatusServiceUnavailable, "Kode redeem tidak dapat diperbarui")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated", "id": id, "active": currentActive, "max_uses": currentMaxUses, "note": currentNote})
}

func (api redeemCodesAPI) adminDelete(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, ok := requireAdmin(ctx, api.pool, w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "Kode redeem tidak ditemukan")
		return
	}
	res, err := api.pool.Exec(ctx, `DELETE FROM redeem_codes WHERE id = $1`, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Kode redeem tidak dapat dihapus")
		return
	}
	if res.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "Kode redeem tidak ditemukan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func (api redeemCodesAPI) clientRedeem(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	ownerID, ok := requireClient(ctx, api.pool, w, r)
	if !ok {
		return
	}
	var payload struct {
		Code   string `json:"code"`
		Label  string `json:"label"`
		Server string `json:"server"`
		Login  string `json:"login"`
	}
	if err := decodeJSON(w, r, &payload, 16<<10); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "Data penukaran kode redeem tidak valid")
		return
	}
	code := normalizeRedeemCode(payload.Code)
	if code == "" {
		writeError(w, http.StatusUnprocessableEntity, "Masukkan kode redeem terlebih dahulu")
		return
	}
	label := strings.TrimSpace(payload.Label)
	if label == "" {
		label = "Akun Server Gratis"
	}
	if len([]rune(label)) > 80 {
		label = string([]rune(label)[:80])
	}
	server := strings.TrimSpace(payload.Server)
	login := strings.TrimSpace(payload.Login)
	if server == "" || len([]rune(server)) > 128 || strings.ContainsAny(server, "\r\n\x00") {
		writeError(w, http.StatusUnprocessableEntity, "Nama server broker MT5 wajib diisi")
		return
	}
	if !redeemLoginPattern.MatchString(login) {
		writeError(w, http.StatusUnprocessableEntity, "Nomor login MT5 wajib berupa angka")
		return
	}

	tx, err := api.pool.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Penukaran kode redeem tidak dapat diproses")
		return
	}
	defer tx.Rollback(ctx)

	var codeID int64
	var plan string
	var rentalDays, maxUses, usedCount int
	var expiresAt sql.NullString
	var active bool
	err = tx.QueryRow(ctx, `
		SELECT id, plan, rental_days, max_uses, used_count, expires_at, active
		FROM redeem_codes
		WHERE code = $1
	`, code).Scan(&codeID, &plan, &rentalDays, &maxUses, &usedCount, &expiresAt, &active)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Kode redeem tidak ditemukan")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Kode redeem tidak dapat diperiksa")
		return
	}
	if !active {
		writeError(w, http.StatusUnprocessableEntity, "Kode redeem sudah dinonaktifkan")
		return
	}
	now := time.Now().UTC()
	if expiresAt.Valid && strings.TrimSpace(expiresAt.String) != "" {
		if exp, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(expiresAt.String)); parseErr == nil && now.After(exp) {
			writeError(w, http.StatusUnprocessableEntity, "Kode redeem sudah kedaluwarsa")
			return
		}
	}
	if usedCount >= maxUses {
		writeError(w, http.StatusConflict, "Kuota pemakaian kode redeem ini sudah habis")
		return
	}

	var alreadyRedeemed int64
	err = tx.QueryRow(ctx, `SELECT id FROM redeem_code_redemptions WHERE code_id = $1 AND user_id = $2`, codeID, ownerID).Scan(&alreadyRedeemed)
	if err == nil {
		writeError(w, http.StatusConflict, "Anda sudah pernah menukarkan kode redeem ini")
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusServiceUnavailable, "Riwayat penukaran kode tidak dapat diperiksa")
		return
	}

	tokenRaw := make([]byte, 32)
	if _, err := rand.Read(tokenRaw); err != nil {
		writeError(w, http.StatusInternalServerError, "Token akun tidak dapat dibuat")
		return
	}
	tokenHash := sha256.Sum256([]byte(hex.EncodeToString(tokenRaw)))
	rentalExpires := now.Add(time.Duration(rentalDays) * 24 * time.Hour).Format(time.RFC3339Nano)
	createdAt := now.Format(time.RFC3339Nano)

	var accountID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO mt5_accounts (
			owner_id, label, server, login, plan, role, execution_mode,
			token_hash, active, created_at, rental_expires_at, ea_mode
		) VALUES ($1, $2, $3, $4, $5, 'follower', 'MANAGED', $6, 1, $7, $8, 'SERVER')
		ON CONFLICT DO NOTHING
		RETURNING id
	`, ownerID, label, server, login, plan, hex.EncodeToString(tokenHash[:]), createdAt, rentalExpires).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusConflict, "Akun MT5 dengan server dan nomor login tersebut sudah terdaftar pada akun Anda")
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Akun server gratis tidak dapat dibuat")
		return
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO redeem_code_redemptions (code_id, user_id, account_id, redeemed_at)
		VALUES ($1, $2, $3, $4)
	`, codeID, ownerID, accountID, createdAt); err != nil {
		writeError(w, http.StatusConflict, "Anda sudah pernah menukarkan kode redeem ini")
		return
	}

	tag, err := tx.Exec(ctx, `
		UPDATE redeem_codes
		SET used_count = used_count + 1
		WHERE id = $1 AND used_count < max_uses
	`, codeID)
	if err != nil || tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "Kuota pemakaian kode redeem ini sudah habis")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "Penukaran kode redeem tidak dapat disimpan")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"status":            "redeemed",
		"account_id":        accountID,
		"code":              code,
		"rental_days":       rentalDays,
		"rental_expires_at": rentalExpires,
		"message":           fmt.Sprintf("Kode redeem berhasil ditukar! Akun server gratis aktif selama %d hari. Masukkan password broker Anda di kartu akun untuk mulai login.", rentalDays),
	})
}
