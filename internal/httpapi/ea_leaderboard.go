package httpapi

import (
	"context"
	"database/sql"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	dbstore "github.com/rnpproject/algentra-backend/internal/database"
)

type eaLeaderboardAPI struct {
	pool *dbstore.Pool
}

type eaLeaderboardEntry struct {
	Rank              int     `json:"rank"`
	AccountID         int64   `json:"account_id"`
	Label             string  `json:"label"`
	MaskedLogin       string  `json:"masked_login"`
	Server            string  `json:"server"`
	EAName            string  `json:"ea_name"`
	Symbol            string  `json:"symbol"`
	Currency          string  `json:"currency"`
	TradeMode         string  `json:"trade_mode"`
	IsLive            bool    `json:"is_live"`
	StartedAt         string  `json:"started_at"`
	LastObservedAt    *string `json:"last_observed_at"`
	InitialBalance    float64 `json:"initial_balance"`
	CurrentBalance    float64 `json:"current_balance"`
	CurrentEquity     float64 `json:"current_equity"`
	RealizedProfit    float64 `json:"realized_profit"`
	FloatingProfit    float64 `json:"floating_profit"`
	TotalProfit       float64 `json:"total_profit"`
	ROIPct            float64 `json:"roi_pct"`
	MaxDrawdownAmount float64 `json:"max_drawdown_amount"`
	MaxDrawdownPct    float64 `json:"max_drawdown_pct"`
	TotalTrades       int     `json:"total_trades"`
	Wins              int     `json:"wins"`
	Losses            int     `json:"losses"`
	WinratePct        float64 `json:"winrate_pct"`
	ProfitFactor      float64 `json:"profit_factor"`
}

func (api eaLeaderboardAPI) register(mux *http.ServeMux) {
	for _, prefix := range []string{"/api/public", "/v1/public"} {
		mux.HandleFunc("GET "+prefix+"/ea-leaderboard", api.list)
	}
}

func maskLoginNumber(login string) string {
	s := strings.TrimSpace(login)
	if len(s) <= 4 {
		return "****"
	}
	if len(s) <= 6 {
		return s[:2] + "***" + s[len(s)-1:]
	}
	return s[:3] + "***" + s[len(s)-3:]
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

func (api eaLeaderboardAPI) list(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	sortBy := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort")))
	if sortBy != "roi" && sortBy != "winrate" {
		sortBy = "profit"
	}

	// Strictly include ONLY accounts running Expert Advisor (ea_mode = 'CUSTOM'),
	// never Copy Trading ('SERVER') accounts.
	rows, err := api.pool.Query(ctx, `
		SELECT a.id, a.label, a.login, a.server,
		       COALESCE(a.custom_ea_name, 'Expert Advisor'),
		       COALESCE(a.custom_ea_symbol, ''),
		       a.custom_ea_paused, a.created_at, a.initial_balance,
		       s.balance, s.equity, s.floating_profit, s.currency, s.trade_mode, s.observed_at,
		       COALESCE(p.status, '')
		FROM mt5_accounts AS a
		LEFT JOIN mt5_account_state AS s ON s.account_id = a.id
		LEFT JOIN managed_copy_profiles AS p ON p.account_id = a.id
		WHERE a.ea_mode = 'CUSTOM'
		  AND a.active = 1
		ORDER BY a.id ASC
	`)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Leaderboard EA tidak dapat dimuat")
		return
	}

	type rawAccount struct {
		id             int64
		label          string
		login          string
		server         string
		eaName         string
		symbol         string
		paused         bool
		createdAt      string
		initialBalance sql.NullFloat64
		balance        sql.NullFloat64
		equity         sql.NullFloat64
		floating       sql.NullFloat64
		currency       sql.NullString
		tradeMode      sql.NullString
		observedAt     sql.NullString
		workerStatus   string
	}
	accounts := make([]rawAccount, 0)
	for rows.Next() {
		var a rawAccount
		if err := rows.Scan(
			&a.id, &a.label, &a.login, &a.server,
			&a.eaName, &a.symbol, &a.paused, &a.createdAt, &a.initialBalance,
			&a.balance, &a.equity, &a.floating, &a.currency, &a.tradeMode, &a.observedAt,
			&a.workerStatus,
		); err != nil {
			rows.Close()
			writeError(w, http.StatusServiceUnavailable, "Data leaderboard EA tidak dapat dibaca")
			return
		}
		accounts = append(accounts, a)
	}
	rows.Close()

	// Load all closed deals for CUSTOM EA accounts in chronological order to
	// compute realized profit, winrate, profit factor, and peak-to-trough max drawdown.
	type dealRow struct {
		accountID int64
		net       float64
	}
	dealsByAccount := make(map[int64][]dealRow, len(accounts))
	dealRows, err := api.pool.Query(ctx, `
		SELECT d.account_id, (d.profit + d.commission + d.swap + d.fee) AS net
		FROM mt5_history_deals AS d
		JOIN mt5_accounts AS a ON a.id = d.account_id
		WHERE a.ea_mode = 'CUSTOM'
		  AND UPPER(d.entry) IN ('OUT', 'INOUT', 'OUT_BY')
		ORDER BY d.account_id ASC, d.deal_time_msc ASC, d.id ASC
	`)
	if err == nil {
		for dealRows.Next() {
			var d dealRow
			if err := dealRows.Scan(&d.accountID, &d.net); err == nil {
				dealsByAccount[d.accountID] = append(dealsByAccount[d.accountID], d)
			}
		}
		dealRows.Close()
	}

	entries := make([]eaLeaderboardEntry, 0, len(accounts))
	totalCombinedProfit := 0.0
	bestROI := 0.0
	winrateSum := 0.0
	winrateCount := 0
	liveCount := 0

	for _, a := range accounts {
		deals := dealsByAccount[a.id]
		var realized, grossProfit, grossLoss float64
		var wins, losses int
		for _, d := range deals {
			realized += d.net
			if d.net > 0 {
				wins++
				grossProfit += d.net
			} else if d.net < 0 {
				losses++
				grossLoss += math.Abs(d.net)
			}
		}
		totalTrades := len(deals)

		curBalance := 0.0
		if a.balance.Valid {
			curBalance = a.balance.Float64
		}
		curEquity := curBalance
		if a.equity.Valid {
			curEquity = a.equity.Float64
		}
		floating := 0.0
		if a.floating.Valid {
			floating = a.floating.Float64
		}

		// Initial balance: use recorded starting balance if available; otherwise
		// infer from current balance minus realized profit.
		initBalance := 0.0
		if a.initialBalance.Valid && a.initialBalance.Float64 > 0 {
			initBalance = a.initialBalance.Float64
		} else if curBalance > 0 {
			inferred := curBalance - realized
			if inferred > 0 {
				initBalance = inferred
			} else {
				initBalance = curBalance
			}
		}

		// Replay balance/equity curve from initial balance to compute peak-to-trough Max Drawdown.
		peak := initBalance
		running := initBalance
		var maxDDAmount, maxDDPct float64
		for _, d := range deals {
			running += d.net
			if running > peak {
				peak = running
			}
			if peak > 0 && running < peak {
				dd := peak - running
				ddPct := (dd / peak) * 100.0
				if ddPct > maxDDPct {
					maxDDPct = ddPct
					maxDDAmount = dd
				}
			}
		}
		if curEquity > 0 {
			if curEquity > peak {
				peak = curEquity
			}
			if peak > 0 && curEquity < peak {
				dd := peak - curEquity
				ddPct := (dd / peak) * 100.0
				if ddPct > maxDDPct {
					maxDDPct = ddPct
					maxDDAmount = dd
				}
			}
		}

		totalProfit := realized + floating
		roiPct := 0.0
		if initBalance > 0 {
			if curEquity > 0 {
				roiPct = ((curEquity - initBalance) / initBalance) * 100.0
			} else {
				roiPct = (totalProfit / initBalance) * 100.0
			}
		}
		winrate := 0.0
		if totalTrades > 0 {
			winrate = (float64(wins) / float64(totalTrades)) * 100.0
		}
		profitFactor := 0.0
		if grossLoss > 0 {
			profitFactor = grossProfit / grossLoss
		} else if grossProfit > 0 {
			profitFactor = 99.99
		}

		currency := "USD"
		if a.currency.Valid && strings.TrimSpace(a.currency.String) != "" {
			currency = strings.TrimSpace(a.currency.String)
		}
		tradeMode := "DEMO"
		if a.tradeMode.Valid && strings.TrimSpace(a.tradeMode.String) != "" {
			tradeMode = strings.ToUpper(strings.TrimSpace(a.tradeMode.String))
		}
		var observedPtr *string
		if a.observedAt.Valid && strings.TrimSpace(a.observedAt.String) != "" {
			val := strings.TrimSpace(a.observedAt.String)
			observedPtr = &val
		}
		isLive := !a.paused && strings.EqualFold(a.workerStatus, "RUNNING")
		if isLive {
			liveCount++
		}

		entry := eaLeaderboardEntry{
			AccountID:         a.id,
			Label:             a.label,
			MaskedLogin:       maskLoginNumber(a.login),
			Server:            a.server,
			EAName:            a.eaName,
			Symbol:            a.symbol,
			Currency:          currency,
			TradeMode:         tradeMode,
			IsLive:            isLive,
			StartedAt:         a.createdAt,
			LastObservedAt:    observedPtr,
			InitialBalance:    round2(initBalance),
			CurrentBalance:    round2(curBalance),
			CurrentEquity:     round2(curEquity),
			RealizedProfit:    round2(realized),
			FloatingProfit:    round2(floating),
			TotalProfit:       round2(totalProfit),
			ROIPct:            round2(roiPct),
			MaxDrawdownAmount: round2(maxDDAmount),
			MaxDrawdownPct:    round2(maxDDPct),
			TotalTrades:       totalTrades,
			Wins:              wins,
			Losses:            losses,
			WinratePct:        round2(winrate),
			ProfitFactor:      round2(profitFactor),
		}
		entries = append(entries, entry)
		totalCombinedProfit += entry.TotalProfit
		if len(entries) == 1 || entry.ROIPct > bestROI {
			bestROI = entry.ROIPct
		}
		if totalTrades > 0 {
			winrateSum += entry.WinratePct
			winrateCount++
		}
	}

	sort.SliceStable(entries, func(i, j int) bool {
		switch sortBy {
		case "roi":
			if entries[i].ROIPct != entries[j].ROIPct {
				return entries[i].ROIPct > entries[j].ROIPct
			}
		case "winrate":
			if entries[i].WinratePct != entries[j].WinratePct {
				return entries[i].WinratePct > entries[j].WinratePct
			}
		}
		if entries[i].TotalProfit != entries[j].TotalProfit {
			return entries[i].TotalProfit > entries[j].TotalProfit
		}
		return entries[i].ROIPct > entries[j].ROIPct
	})

	for i := range entries {
		entries[i].Rank = i + 1
	}

	avgWinrate := 0.0
	if winrateCount > 0 {
		avgWinrate = round2(winrateSum / float64(winrateCount))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"sort":  sortBy,
		"items": entries,
		"summary": map[string]any{
			"total_ea_accounts":     len(entries),
			"live_ea_accounts":      liveCount,
			"total_combined_profit": round2(totalCombinedProfit),
			"best_roi_pct":          round2(bestROI),
			"avg_winrate_pct":       avgWinrate,
		},
	})
}
