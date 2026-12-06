"use client";

import { useEffect, useMemo, useState } from "react";
import { apiRequest } from "../lib/api";

export type EaCatalogItem = {
  id: number;
  slug: string;
  name: string;
  tagline: string;
  strategy_type: string;
  symbol: string;
  timeframe: string;
  risk_level: "LOW" | "MEDIUM" | "HIGH" | string;
  min_deposit: string;
  description: string;
  highlights: string[];
  backtest_period: string;
  backtest_net_profit: string;
  backtest_winrate: string;
  backtest_drawdown: string;
  backtest_profit_factor: string;
  backtest_total_trades: string;
  backtest_notes: string;
  backtest_image: string;
  has_ea_file: boolean;
  ea_file_name: string;
  ea_default_params: string;
  badge: string;
  is_published: boolean;
  sort_order: number;
  created_at: string;
  updated_at: string;
};

function riskLabel(risk: string): string {
  switch (risk.toUpperCase()) {
    case "LOW":
      return "Risiko Rendah";
    case "HIGH":
      return "Risiko Tinggi";
    default:
      return "Risiko Menengah";
  }
}

function riskClass(risk: string): string {
  switch (risk.toUpperCase()) {
    case "LOW":
      return "ea-risk ea-risk--low";
    case "HIGH":
      return "ea-risk ea-risk--high";
    default:
      return "ea-risk ea-risk--medium";
  }
}

export function EaCatalogPage() {
  const [items, setItems] = useState<EaCatalogItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [search, setSearch] = useState("");
  const [riskFilter, setRiskFilter] = useState<string>("ALL");
  const [strategyFilter, setStrategyFilter] = useState<string>("ALL");
  const [selected, setSelected] = useState<EaCatalogItem | null>(null);
  const [isClientLoggedIn, setIsClientLoggedIn] = useState(false);

  useEffect(() => {
    let alive = true;
    apiRequest<{ client?: boolean }>("auth/session")
      .then((info) => {
        if (alive) setIsClientLoggedIn(Boolean(info.client));
      })
      .catch(() => {
        if (alive) setIsClientLoggedIn(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  function useEaHref(item: EaCatalogItem): string {
    if (isClientLoggedIn) {
      return item.has_ea_file ? `/account?catalog_ea=${item.id}` : "/account";
    }
    return "/register";
  }

  useEffect(() => {
    let alive = true;
    setLoading(true);
    apiRequest<{ items?: EaCatalogItem[] }>("public/ea-catalog")
      .then((res) => {
        if (!alive) return;
        setItems(Array.isArray(res.items) ? res.items : []);
        setError("");
      })
      .catch((reason) => {
        if (!alive) return;
        setError(reason instanceof Error ? reason.message : "Gagal memuat katalog Expert Advisor.");
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  useEffect(() => {
    if (!selected) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setSelected(null);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [selected]);

  const strategies = useMemo(() => {
    const unique = new Set<string>();
    items.forEach((item) => {
      if (item.strategy_type.trim()) unique.add(item.strategy_type.trim());
    });
    return Array.from(unique).sort((a, b) => a.localeCompare(b));
  }, [items]);

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase();
    return items.filter((item) => {
      if (riskFilter !== "ALL" && item.risk_level.toUpperCase() !== riskFilter) return false;
      if (strategyFilter !== "ALL" && item.strategy_type !== strategyFilter) return false;
      if (!q) return true;
      const haystack = [
        item.name,
        item.tagline,
        item.strategy_type,
        item.symbol,
        item.timeframe,
        item.description,
        item.badge,
        ...item.highlights,
      ]
        .join(" ")
        .toLowerCase();
      return haystack.includes(q);
    });
  }, [items, search, riskFilter, strategyFilter]);

  return (
    <main id="main-content" className="page-shell ea-catalog-page">
      <section className="ea-catalog-hero">
        <div className="ea-catalog-hero__content">
          <span className="eyebrow">CATALOG EXPERT ADVISOR</span>
          <h1>Pilihan Expert Advisor &amp; Data Backtest</h1>
          <p className="page-description">
            Tinjau strategi otomatis yang tersedia di Algentra Capital lengkap dengan spesifikasi
            pair, profil risiko, penjelasan cara kerja, serta ringkasan hasil backtest historis.
          </p>
        </div>
        <div className="ea-catalog-hero__meta">
          <div className="ea-hero-stat">
            <span>EA Tersedia</span>
            <strong>{items.length}</strong>
          </div>
          <div className="ea-hero-stat">
            <span>Strategi</span>
            <strong>{strategies.length || 1}</strong>
          </div>
          <a className="ea-hero-cta" href="/register">
            Mulai Copy Trading
          </a>
        </div>
      </section>

      <section className="ea-catalog-toolbar" aria-label="Filter katalog Expert Advisor">
        <div className="ea-catalog-search">
          <input
            type="search"
            placeholder="Cari nama EA, pair (misal XAUUSD), atau strategi…"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            aria-label="Cari Expert Advisor"
          />
        </div>
        <div className="ea-catalog-filters">
          <div className="ea-pill-group" role="group" aria-label="Filter tingkat risiko">
            {[
              { value: "ALL", label: "Semua Risiko" },
              { value: "LOW", label: "Rendah" },
              { value: "MEDIUM", label: "Menengah" },
              { value: "HIGH", label: "Tinggi" },
            ].map((option) => (
              <button
                key={option.value}
                type="button"
                className={`ea-filter-pill${riskFilter === option.value ? " is-active" : ""}`}
                onClick={() => setRiskFilter(option.value)}
              >
                {option.label}
              </button>
            ))}
          </div>
          {strategies.length > 1 && (
            <select
              className="ea-strategy-select"
              value={strategyFilter}
              onChange={(event) => setStrategyFilter(event.target.value)}
              aria-label="Filter jenis strategi"
            >
              <option value="ALL">Semua Strategi</option>
              {strategies.map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </select>
          )}
        </div>
      </section>

      {error && (
        <div className="ea-catalog-empty" role="alert">
          <p>{error}</p>
        </div>
      )}

      {loading ? (
        <div className="app-loading app-loading--inline" role="status" aria-live="polite">
          <span className="app-loading__spinner" aria-hidden="true" />
          <p>Memuat katalog Expert Advisor…</p>
        </div>
      ) : filtered.length === 0 ? (
        <div className="ea-catalog-empty">
          <h3>Belum ada Expert Advisor yang cocok</h3>
          <p>Coba ubah kata kunci pencarian atau pilih filter risiko lainnya.</p>
        </div>
      ) : (
        <section className="ea-catalog-grid" aria-label="Daftar Expert Advisor">
          {filtered.map((item) => (
            <article key={item.id} className="ea-card">
              <div className="ea-card__top">
                <div className="ea-card__chips">
                  {item.badge && <span className="ea-badge">{item.badge}</span>}
                  {item.has_ea_file && <span className="ea-pub-pill is-live">Siap Pasang</span>}
                  <span className={riskClass(item.risk_level)}>{riskLabel(item.risk_level)}</span>
                </div>
                <span className="ea-symbol-chip">
                  {item.symbol} · {item.timeframe}
                </span>
              </div>

              <div className="ea-card__head">
                <h2>{item.name}</h2>
                {item.tagline && <p className="ea-card__tagline">{item.tagline}</p>}
              </div>

              <div className="ea-card__meta-row">
                <span>
                  <small>Strategi</small>
                  <b>{item.strategy_type || "Automated"}</b>
                </span>
                <span>
                  <small>Min. Deposit</small>
                  <b>{item.min_deposit || "Fleksibel"}</b>
                </span>
                {item.backtest_period && (
                  <span>
                    <small>Periode Uji</small>
                    <b>{item.backtest_period}</b>
                  </span>
                )}
              </div>

              <div className="ea-bt-grid" aria-label="Ringkasan hasil backtest">
                <div className="ea-bt-metric">
                  <span>Net Profit</span>
                  <strong className="is-positive">{item.backtest_net_profit || "-"}</strong>
                </div>
                <div className="ea-bt-metric">
                  <span>Winrate</span>
                  <strong>{item.backtest_winrate || "-"}</strong>
                </div>
                <div className="ea-bt-metric">
                  <span>Max DD</span>
                  <strong className="is-warn">{item.backtest_drawdown || "-"}</strong>
                </div>
                <div className="ea-bt-metric">
                  <span>Profit Factor</span>
                  <strong>{item.backtest_profit_factor || "-"}</strong>
                </div>
              </div>

              {item.backtest_image && (
                <button
                  type="button"
                  className="ea-card__thumb"
                  onClick={() => setSelected(item)}
                  aria-label={`Lihat grafik backtest ${item.name}`}
                >
                  <img src={item.backtest_image} alt={`Hasil backtest ${item.name}`} loading="lazy" />
                  <span>Klik untuk perbesar hasil backtest</span>
                </button>
              )}

              {item.highlights.length > 0 && (
                <ul className="ea-card__highlights">
                  {item.highlights.slice(0, 3).map((point, index) => (
                    <li key={`${item.id}-h-${index}`}>{point}</li>
                  ))}
                </ul>
              )}

              <div className="ea-card__actions">
                <button type="button" onClick={() => setSelected(item)}>
                  Detail &amp; Backtest
                </button>
                <a className="secondary ea-card__link" href={useEaHref(item)}>
                  {item.has_ea_file && isClientLoggedIn ? "Pasang di Akun" : "Gunakan EA"}
                </a>
              </div>
            </article>
          ))}
        </section>
      )}

      {selected && (
        <div
          className="ea-modal-backdrop"
          role="dialog"
          aria-modal="true"
          aria-labelledby="ea-modal-title"
          onClick={(event) => {
            if (event.target === event.currentTarget) setSelected(null);
          }}
        >
          <div className="ea-modal">
            <div className="ea-modal__header">
              <div>
                <div className="ea-card__chips">
                  {selected.badge && <span className="ea-badge">{selected.badge}</span>}
                  <span className={riskClass(selected.risk_level)}>{riskLabel(selected.risk_level)}</span>
                  <span className="ea-symbol-chip">
                    {selected.symbol} · {selected.timeframe}
                  </span>
                </div>
                <h2 id="ea-modal-title">{selected.name}</h2>
                {selected.tagline && <p className="ea-card__tagline">{selected.tagline}</p>}
              </div>
              <button
                type="button"
                className="secondary ea-modal__close"
                onClick={() => setSelected(null)}
                aria-label="Tutup detail EA"
              >
                ✕
              </button>
            </div>

            <div className="ea-modal__body">
              <div className="ea-modal__section">
                <h3>Penjelasan Expert Advisor</h3>
                <p className="ea-modal__desc">
                  {selected.description || "Belum ada deskripsi rinci untuk Expert Advisor ini."}
                </p>
                <div className="ea-card__meta-row">
                  <span>
                    <small>Jenis Strategi</small>
                    <b>{selected.strategy_type || "-"}</b>
                  </span>
                  <span>
                    <small>Instrumen</small>
                    <b>{selected.symbol || "-"}</b>
                  </span>
                  <span>
                    <small>Timeframe</small>
                    <b>{selected.timeframe || "-"}</b>
                  </span>
                  <span>
                    <small>Minimal Deposit</small>
                    <b>{selected.min_deposit || "-"}</b>
                  </span>
                </div>
              </div>

              {selected.highlights.length > 0 && (
                <div className="ea-modal__section">
                  <h3>Keunggulan &amp; Karakteristik</h3>
                  <ul className="ea-card__highlights ea-card__highlights--full">
                    {selected.highlights.map((point, index) => (
                      <li key={`modal-h-${index}`}>{point}</li>
                    ))}
                  </ul>
                </div>
              )}

              <div className="ea-modal__section">
                <h3>Hasil Backtest</h3>
                {selected.backtest_period && (
                  <p className="ea-modal__period">Periode pengujian: <b>{selected.backtest_period}</b></p>
                )}
                <div className="ea-bt-grid ea-bt-grid--detail">
                  <div className="ea-bt-metric">
                    <span>Net Profit</span>
                    <strong className="is-positive">{selected.backtest_net_profit || "-"}</strong>
                  </div>
                  <div className="ea-bt-metric">
                    <span>Winrate</span>
                    <strong>{selected.backtest_winrate || "-"}</strong>
                  </div>
                  <div className="ea-bt-metric">
                    <span>Max Drawdown</span>
                    <strong className="is-warn">{selected.backtest_drawdown || "-"}</strong>
                  </div>
                  <div className="ea-bt-metric">
                    <span>Profit Factor</span>
                    <strong>{selected.backtest_profit_factor || "-"}</strong>
                  </div>
                  <div className="ea-bt-metric">
                    <span>Total Trade</span>
                    <strong>{selected.backtest_total_trades || "-"}</strong>
                  </div>
                </div>

                {selected.backtest_image && (
                  <div className="ea-modal__image">
                    <img src={selected.backtest_image} alt={`Grafik backtest ${selected.name}`} />
                  </div>
                )}

                {selected.backtest_notes && (
                  <p className="ea-modal__notes">{selected.backtest_notes}</p>
                )}
                <p className="ea-modal__disclaimer">
                  * Hasil backtest bersifat historis untuk menggambarkan karakteristik strategi dan
                  tidak menjamin kinerja yang sama di masa depan.
                </p>
              </div>
            </div>

            <div className="ea-modal__footer">
              <button type="button" className="secondary" onClick={() => setSelected(null)}>
                Tutup
              </button>
              <a className="ea-hero-cta" href={useEaHref(selected)}>
                {selected.has_ea_file && isClientLoggedIn
                  ? "Pasang EA Ini di Akun MT5"
                  : "Daftar & Aktifkan EA Ini"}
              </a>
            </div>
          </div>
        </div>
      )}
    </main>
  );
}
