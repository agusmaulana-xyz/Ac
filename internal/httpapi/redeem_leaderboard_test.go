package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/rnpproject/algentra-backend/internal/database"
)

func setupRedeemLeaderboardTest(t *testing.T) (*http.ServeMux, *database.Pool, *sessionState, *sessionState, int64) {
	t.Helper()
	ctx := context.Background()
	dbFile := filepath.Join(t.TempDir(), "test.db")
	pool, err := database.Open(ctx, dbFile)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(pool.Close)

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := pool.Exec(ctx, `INSERT INTO admin_users(username, password_hash, created_at) VALUES('admin', 'hash', $1)`, now); err != nil {
		t.Fatal(err)
	}
	var clientID int64
	if err := pool.QueryRow(ctx, `INSERT INTO client_users(email, password_hash, verified_at, created_at) VALUES('client@example.com', 'hash', $1, $1) RETURNING id`, now).Scan(&clientID); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	redeemCodesAPI{pool: pool}.register(mux)
	eaLeaderboardAPI{pool: pool}.register(mux)

	adminSess := &sessionState{Values: map[string]any{}}
	adminSess.SetAdmin("admin")
	if _, err := adminSess.CSRFToken(); err != nil {
		t.Fatal(err)
	}

	clientSess := &sessionState{Values: map[string]any{}}
	clientSess.SetClient(clientID, false)
	if _, err := clientSess.CSRFToken(); err != nil {
		t.Fatal(err)
	}

	return mux, pool, adminSess, clientSess, clientID
}

func withSession(req *http.Request, s *sessionState) *http.Request {
	csrf, _ := s.CSRFToken()
	req.Header.Set("X-CSRF-Token", csrf)
	return req.WithContext(context.WithValue(req.Context(), sessionContextKey{}, s))
}

func TestRedeemCodesEndToEnd(t *testing.T) {
	mux, pool, adminSess, clientSess, _ := setupRedeemLeaderboardTest(t)

	// 1. Admin creates a redeem code
	createBody := bytes.NewBufferString(`{"code":"FREE30TEST","rental_days":30,"max_uses":2,"note":"Promo launching"}`)
	req := withSession(httptest.NewRequest(http.MethodPost, "/api/admin/redeem-codes", createBody), adminSess)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create redeem code status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Client redeems the code -> gets free MANAGED RENTAL account
	redeemBody := bytes.NewBufferString(`{"code":"free30test","label":"Akun Gratis 1","server":"Exness-MT5Trial6","login":"414582948"}`)
	req = withSession(httptest.NewRequest(http.MethodPost, "/api/mt5/redeem", redeemBody), clientSess)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("client redeem status=%d body=%s", rec.Code, rec.Body.String())
	}
	var redeemResp struct {
		AccountID  int64  `json:"account_id"`
		RentalDays int    `json:"rental_days"`
		Status     string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &redeemResp); err != nil {
		t.Fatal(err)
	}
	if redeemResp.AccountID <= 0 || redeemResp.RentalDays != 30 || redeemResp.Status != "redeemed" {
		t.Fatalf("unexpected redeem response: %+v", redeemResp)
	}

	// 3. Same client cannot redeem same code twice
	redeemBody2 := bytes.NewBufferString(`{"code":"FREE30TEST","label":"Akun Gratis 2","server":"Exness-MT5Trial6","login":"999999999"}`)
	req = withSession(httptest.NewRequest(http.MethodPost, "/api/mt5/redeem", redeemBody2), clientSess)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate redeem, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 4. Verify account exists in mt5_accounts with MANAGED RENTAL & used_count=1
	var plan, execMode string
	var usedCount int
	if err := pool.QueryRow(context.Background(), `SELECT plan, execution_mode FROM mt5_accounts WHERE id = $1`, redeemResp.AccountID).Scan(&plan, &execMode); err != nil {
		t.Fatal(err)
	}
	if plan != "RENTAL" || execMode != "MANAGED" {
		t.Fatalf("got plan=%s execMode=%s, want RENTAL/MANAGED", plan, execMode)
	}
	if err := pool.QueryRow(context.Background(), `SELECT used_count FROM redeem_codes WHERE code = 'FREE30TEST'`).Scan(&usedCount); err != nil {
		t.Fatal(err)
	}
	if usedCount != 1 {
		t.Fatalf("used_count=%d, want 1", usedCount)
	}
}

func TestEALeaderboardExcludesCopyTradingAndComputesDrawdown(t *testing.T) {
	mux, pool, _, _, ownerID := setupRedeemLeaderboardTest(t)
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339)

	// Account 1: CUSTOM EA (initial 1000, deals +300, -100, +250 => realized +450, floating +50, DD = 100/1300 = 7.69%)
	var ea1ID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO mt5_accounts(owner_id,label,server,login,plan,role,execution_mode,token_hash,active,created_at,ea_mode,custom_ea_name,custom_ea_symbol,initial_balance)
		VALUES($1,'EA Pro Gold','Exness-MT5Real','414582948','RENTAL','follower','MANAGED','hash1',1,$2,'CUSTOM','EMA_Hedging.ex5','XAUUSDm',1000.0)
		RETURNING id
	`, ownerID, now).Scan(&ea1ID); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `
		INSERT INTO mt5_account_state(account_id,balance,equity,floating_profit,margin,free_margin,currency,trade_mode,allow_live_trading,terminal_trade_allowed,expert_trade_allowed,open_position_ids_json,history_cursor,history_cursor_msc,observed_at)
		VALUES($1,1450.0,1500.0,50.0,10,1490,'USD','REAL',1,1,1,'[]','0',0,$2)
	`, ea1ID, now)
	_, _ = pool.Exec(ctx, `
		INSERT INTO mt5_history_deals(account_id,deal_ticket,position_id,deal_time,deal_time_msc,symbol,action,entry,volume,price,profit,commission,swap,fee) VALUES
		($1,'t1','p1',$2,1000,'XAUUSDm','BUY','OUT',0.1,3700,300,0,0,0),
		($1,'t2','p2',$2,2000,'XAUUSDm','SELL','OUT',0.1,3710,-100,0,0,0),
		($1,'t3','p3',$2,3000,'XAUUSDm','BUY','OUT',0.1,3720,250,0,0,0)
	`, ea1ID, now)

	// Account 2: SERVER (Copy Trading) — MUST BE EXCLUDED from EA Leaderboard!
	var copyID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO mt5_accounts(owner_id,label,server,login,plan,role,execution_mode,token_hash,active,created_at,ea_mode,initial_balance)
		VALUES($1,'Copy Trading Only','Exness-MT5Real','999888777','RENTAL','follower','MANAGED','hash2',1,$2,'SERVER',1000.0)
		RETURNING id
	`, ownerID, now).Scan(&copyID); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `
		INSERT INTO mt5_account_state(account_id,balance,equity,floating_profit,margin,free_margin,currency,trade_mode,allow_live_trading,terminal_trade_allowed,expert_trade_allowed,open_position_ids_json,history_cursor,history_cursor_msc,observed_at)
		VALUES($1,9999.0,9999.0,0.0,0,9999,'USD','REAL',1,1,1,'[]','0',0,$2)
	`, copyID, now)

	req := httptest.NewRequest(http.MethodGet, "/api/public/ea-leaderboard?sort=profit", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("leaderboard status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Items []eaLeaderboardEntry `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("expected 1 CUSTOM EA account (excluding Copy Trading), got %d: %+v", len(resp.Items), resp.Items)
	}
	got := resp.Items[0]
	if got.Rank != 1 || got.AccountID != ea1ID || got.InitialBalance != 1000 || got.TotalProfit != 500 || got.ROIPct != 50 {
		t.Fatalf("unexpected leaderboard entry: %+v", got)
	}
	if got.MaxDrawdownAmount != 100 || got.MaxDrawdownPct < 7.6 || got.MaxDrawdownPct > 7.75 {
		t.Fatalf("unexpected drawdown: amount=%.2f pct=%.2f", got.MaxDrawdownAmount, got.MaxDrawdownPct)
	}
	if got.MaskedLogin != "414***948" || got.TotalTrades != 3 || got.Wins != 2 || got.Losses != 1 {
		t.Fatalf("unexpected metadata/trades: %+v", got)
	}
}
