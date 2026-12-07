"use client";

import { useCallback, useEffect, useState } from "react";
import { apiRequest } from "../lib/api";

function formatWibDate(value: string | null | undefined): string {
  if (!value) return "—";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    day: "2-digit",
    month: "short",
    year: "numeric",
  }).format(d);
}

type LeaderboardEntry = {
  rank: number;
  account_id: number;
  label: string;
  masked_login: string;
  server: string;
  ea_name: string;
  symbol: string;
  currency: string;
  trade_mode: string;
  is_live: boolean;
  started_at: string;
  last_observed_at: string | null;
  initial_balance: number;
  current_balance: number;
  current_equity: number;
  realized_profit: number;
  floating_profit: number;
  total_profit: number;
  roi_pct: number;
  max_drawdown_amount: number;
  max_drawdown_pct: number;
  total_trades: number;
  wins: number;
  losses: number;
  winrate_pct: number;
  profit_factor: number;
};

type LeaderboardSummary = {
  total_ea_accounts: number;
  live_ea_accounts: number;
  total_combined_profit: number;
  best_roi_pct: number;
  avg_winrate_pct: number;
};

type SortKey = "profit" | "roi" | "winrate";

function formatMoney(amount: number, currency = "USD", signed = false): string {
  const num = Number.isFinite(amount) ? amount : 0;
  const sign = signed ? (num > 0 ? "+" : num < 0 ? "-" : "") : num < 0 ? "-" : "";
  const formatted = Math.abs(num).toLocaleString("id-ID", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  return `${sign}${formatted} ${currency}`;
}

function formatPct(value: number, signed = false): string {
  const num = Number.isFinite(value) ? value : 0;
  const sign = signed && num > 0 ? "+" : "";
  return `${sign}${num.toFixed(2)}%`;
}

export function EaLeaderboardPage() {
  const [items, setItems] = useState<LeaderboardEntry[]>([]);
  const [summary, setSummary] = useState<LeaderboardSummary>({
    total_ea_accounts: 0,
    live_ea_accounts: 0,
    total_combined_profit: 0,
    best_roi_pct: 0,
    avg_winrate_pct: 0,
  });
  const [sortBy, setSortBy] = useState<SortKey>("profit");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async (sort: SortKey) => {
    setLoading(true);
    setError("");
    try {
      const data = await apiRequest<{
        items?: LeaderboardEntry[];
        summary?: LeaderboardSummary;
      }>(`public/ea-leaderboard?sort=${encodeURIComponent(sort)}`);
      setItems(Array.isArray(data.items) ? data.items : []);
      if (data.summary) setSummary(data.summary);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Leaderboard EA belum dapat dimuat.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load(sortBy);
  }, [load, sortBy]);

  const podium = items.slice(0, 3);

  return (
    <main className="page-shell ea-catalog-page" id="main-content" tabIndex={-1}>
      <section className="ea-catalog-hero">
        <div className="ea-catalog-hero__content">
          <span className="eyebrow">LEADERBOARD EXPERT ADVISOR</span>
          <h1>Peringkat Profit Akun Expert Advisor</h1>
          <p className="page-description">
            Transparansi performa real-time seluruh akun yang menjalankan Expert Advisor di server Algentra Capital (khusus akun mode EA, tidak termasuk akun Copy Trading).
          </p>
        </div>
        <div className="ea-catalog-hero__meta">
          <div className="ea-hero-stat">
            <span>Akun EA Terhubung</span>
            <strong>{summary.total_ea_accounts}</strong>
          </div>
          <div className="ea-hero-stat">
            <span>Sedang Live</span>
            <strong>{summary.live_ea_accounts}</strong>
          </div>
          <div className="ea-hero-stat">
            <span>ROI Tertinggi</span>
            <strong className={summary.best_roi_pct >= 0 ? "tone-pos" : "tone-neg"}>
              {formatPct(summary.best_roi_pct, true)}
            </strong>
          </div>
          <div className="ea-hero-stat">
            <span>Rata-rata Winrate</span>
            <strong>{formatPct(summary.avg_winrate_pct)}</strong>
          </div>
          <a className="ea-hero-cta" href="/account">
            Jalankan EA Anda →
          </a>
        </div>
      </section>

      <div className="ea-catalog-toolbar">
        <div className="ea-pill-group" role="tablist" aria-label="Urutkan leaderboard">
          {(
            [
              { key: "profit", label: "Profit Tertinggi" },
              { key: "roi", label: "ROI (%) Tertinggi" },
              { key: "winrate", label: "Winrate Tertinggi" },
            ] as const
          ).map((tab) => (
            <button
              key={tab.key}
              type="button"
              role="tab"
              aria-selected={sortBy === tab.key}
              className={`ea-filter-pill${sortBy === tab.key ? " is-active" : ""}`}
              onClick={() => setSortBy(tab.key)}
            >
              {tab.label}
            </button>
          ))}
        </div>
        <button type="button" className="secondary" onClick={() => void load(sortBy)} disabled={loading}>
          {loading ? "Memuat…" : "Segarkan Data"}
        </button>
      </div>

      {error ? (
        <div className="notice-box" role="alert">
          {error}
        </div>
      ) : null}

      {!loading && items.length === 0 ? (
        <div className="ea-catalog-empty">
          <h3>Belum ada akun Expert Advisor di leaderboard</h3>
          <p>Hubungkan akun MT5 Anda dan aktifkan Expert Advisor di Portal Klien untuk tampil di peringkat ini.</p>
        </div>
      ) : null}

      {podium.length > 0 ? (
        <div className="lb-podium">
          {podium.map((entry) => (
            <article key={entry.account_id} className={`lb-podium-card lb-podium-card--rank-${entry.rank}`}>
              <div className="lb-podium-card__top">
                <span className={`lb-rank-badge lb-rank-badge--${entry.rank}`}>#{entry.rank}</span>
                <span className={`ea-pub-pill${entry.is_live ? " is-live" : ""}`}>
                  {entry.is_live ? "LIVE" : "STANDBY"}
                </span>
              </div>
              <div className="lb-podium-card__head">
                <h2>{entry.label}</h2>
                <p className="muted">
                  {entry.ea_name}
                  {entry.symbol ? ` · ${entry.symbol}` : ""} · {entry.masked_login} ({entry.trade_mode})
                </p>
              </div>
              <div className="lb-podium-card__profit">
                <span>Total Profit</span>
                <strong className={entry.total_profit >= 0 ? "tone-pos" : "tone-neg"}>
                  {formatMoney(entry.total_profit, entry.currency, true)}
                </strong>
                <small className={entry.roi_pct >= 0 ? "tone-pos" : "tone-neg"}>
                  ROI {formatPct(entry.roi_pct, true)}
                </small>
              </div>
              <div className="ea-bt-grid">
                <div className="ea-bt-metric">
                  <span>Saldo Awal</span>
                  <strong>{formatMoney(entry.initial_balance, entry.currency)}</strong>
                </div>
                <div className="ea-bt-metric">
                  <span>Equity</span>
                  <strong>{formatMoney(entry.current_equity, entry.currency)}</strong>
                </div>
                <div className="ea-bt-metric">
                  <span>Max DD</span>
                  <strong className="is-warn">{formatPct(entry.max_drawdown_pct)}</strong>
                </div>
                <div className="ea-bt-metric">
                  <span>Winrate</span>
                  <strong className="is-positive">{formatPct(entry.winrate_pct)}</strong>
                </div>
              </div>
            </article>
          ))}
        </div>
      ) : null}

      {items.length > 0 ? (
        <section>
          <h2>Detail Lengkap Peringkat Akun EA</h2>
          <p className="section-help">
            Menampilkan saldo awal saat mulai running, saldo & equity terkini, total profit, Max Drawdown (DD), winrate, profit factor, dan jumlah transaksi.
          </p>
          <div className="table-wrap" style={{ marginTop: "14px" }}>
            <table className="lb-table">
              <thead>
                <tr>
                  <th>Rank</th>
                  <th>Akun & Expert Advisor</th>
                  <th>Saldo Awal</th>
                  <th>Saldo / Equity</th>
                  <th>Total Profit</th>
                  <th>ROI</th>
                  <th>Max DD</th>
                  <th>Winrate & Trade</th>
                  <th>Profit Factor</th>
                  <th>Mulai Running</th>
                </tr>
              </thead>
              <tbody>
                {items.map((entry) => (
                  <tr key={entry.account_id}>
                    <td>
                      <span className={`lb-rank-badge lb-rank-badge--${entry.rank <= 3 ? entry.rank : "other"}`}>
                        #{entry.rank}
                      </span>
                    </td>
                    <td>
                      <div className="lb-account-cell">
                        <strong>{entry.label}</strong>
                        <span className="muted">
                          {entry.ea_name}
                          {entry.symbol ? ` · ${entry.symbol}` : ""}
                        </span>
                        <small className="muted">
                          {entry.masked_login} · {entry.server} · {entry.trade_mode} ·{" "}
                          <span className={entry.is_live ? "tone-pos" : "tone-muted"}>
                            {entry.is_live ? "LIVE" : "STANDBY"}
                          </span>
                        </small>
                      </div>
                    </td>
                    <td className="num">{formatMoney(entry.initial_balance, entry.currency)}</td>
                    <td className="num">
                      <div>{formatMoney(entry.current_balance, entry.currency)}</div>
                      <small className="muted">Eq: {formatMoney(entry.current_equity, entry.currency)}</small>
                    </td>
                    <td className={`num ${entry.total_profit >= 0 ? "tone-pos" : "tone-neg"}`}>
                      <strong>{formatMoney(entry.total_profit, entry.currency, true)}</strong>
                      <div>
                        <small className="muted">
                          Float: {formatMoney(entry.floating_profit, entry.currency, true)}
                        </small>
                      </div>
                    </td>
                    <td className={`num ${entry.roi_pct >= 0 ? "tone-pos" : "tone-neg"}`}>
                      <strong>{formatPct(entry.roi_pct, true)}</strong>
                    </td>
                    <td className="num tone-warn">
                      <strong>{formatPct(entry.max_drawdown_pct)}</strong>
                      <div>
                        <small className="muted">
                          -{formatMoney(entry.max_drawdown_amount, entry.currency)}
                        </small>
                      </div>
                    </td>
                    <td className="num">
                      <strong>{formatPct(entry.winrate_pct)}</strong>
                      <div>
                        <small className="muted">
                          {entry.wins}W / {entry.losses}L ({entry.total_trades})
                        </small>
                      </div>
                    </td>
                    <td className="num">
                      {entry.profit_factor >= 99.99 ? "∞" : entry.profit_factor.toFixed(2)}
                    </td>
                    <td>
                      <small className="muted">{formatWibDate(entry.started_at)}</small>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      ) : null}
    </main>
  );
}
