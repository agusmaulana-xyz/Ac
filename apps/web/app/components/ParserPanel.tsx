"use client";

import { FormEvent, useState } from "react";
import { apiRequest } from "../lib/api";

type ParserTestResponse = {
  classification?: {
    is_signal?: boolean;
    type?: string;
    action?: string | null;
    order_type?: string | null;
    symbol?: string | null;
    entry?: number | null;
    entry_low?: number | null;
    entry_high?: number | null;
    tp?: number[];
    sl?: number | null;
    confidence?: number;
    reason?: string;
  };
  normalized_text?: string | null;
  rr_mode?: string;
  status?: string;
  symbol?: string | null;
  validation_reason?: string;
};

export function ParserPanel() {
  const [message, setMessage] = useState("");
  const [context, setContext] = useState("");
  const [parsed, setParsed] = useState<ParserTestResponse | null>(null);
  const [result, setResult] = useState("Masukkan pesan untuk menguji parser.");
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setParsed(null);
    setResult("Memproses…");
    try {
      const payload = await apiRequest<ParserTestResponse>("parser/test", {
        method: "POST",
        body: JSON.stringify({ message, context: context || null }),
      });
      setParsed(payload);
      setResult(JSON.stringify(payload, null, 2));
    } catch (reason) {
      setResult(reason instanceof Error ? reason.message : "Permintaan tidak berhasil.");
    } finally {
      setBusy(false);
    }
  }

  const cls = parsed?.classification;
  const statusTone =
    parsed?.status === "PENDING"
      ? "ok"
      : parsed?.status === "IGNORED"
        ? "warn"
        : parsed?.status
          ? "err"
          : "";
  const statusLabel =
    parsed?.status === "PENDING"
      ? "Siap Dieksekusi EA (Valid)"
      : parsed?.status === "IGNORED"
        ? "Diabaikan (Bukan Sinyal Baru)"
        : parsed?.status === "REJECTED"
          ? "Ditolak"
          : parsed?.status || "-";
  const entryDisplay =
    cls?.entry != null
      ? String(cls.entry)
      : cls?.entry_low != null && cls?.entry_high != null
        ? `${cls.entry_low} – ${cls.entry_high}`
        : cls?.order_type === "MARKET"
          ? "MARKET"
          : "-";

  return (
    <main className="page-shell dashboard-page" id="main-content">
      <div className="page-heading">
        <div>
          <span className="eyebrow">Signal lab</span>
          <h1>Tes Parser Signal</h1>
          <p className="page-description">
            Uji format pesan sebelum mengaktifkan whitelist. Hasil ini hanya simulasi validasi dan tidak mengirim order
            ke MT5.
          </p>
        </div>
      </div>
      <section className="parser-form-panel">
        <form id="parser-form" className="parser-form" onSubmit={(event) => void submit(event)}>
          <div className="parser-field">
            <label htmlFor="message">
              Pesan sinyal Telegram
              <small className="field-help">
                Tempel teks sinyal asli dari channel. Mode Risk/Reward aktif akan diterapkan otomatis.
              </small>
            </label>
            <textarea
              id="message"
              required
              placeholder="Contoh: XAUUSD BUY 3749/3746 TP1 3753 SL 3736"
              value={message}
              onChange={(event) => setMessage(event.target.value)}
            />
          </div>
          <details className="parser-raw-details">
            <summary>Konteks pesan sebelumnya (opsional)</summary>
            <div className="parser-field parser-field--context" style={{ marginTop: 10 }}>
              <textarea
                id="context"
                placeholder="Isi hanya jika pesan terbaru melanjutkan arah/simbol dari pesan sebelumnya."
                value={context}
                onChange={(event) => setContext(event.target.value)}
              />
            </div>
          </details>
          <div className="parser-actions">
            <button type="submit" disabled={busy} aria-busy={busy}>{busy ? "Memproses…" : "Uji Parser"}</button>
          </div>
        </form>
      </section>
      <section className="parser-result" aria-labelledby="parser-result-title">
        <div className="parser-result-heading">
          <h2 id="parser-result-title">Hasil parsing</h2>
          <p className="section-help">
            Ringkasan eksekusi yang akan dikirim ke EA Master.
          </p>
        </div>
        {parsed ? (
          <div className="parser-summary-card" aria-live="polite">
            <div className="parser-summary-head">
              <span className={`parser-badge parser-badge--${statusTone}`}>{statusLabel}</span>
              <span className="muted" style={{ fontSize: 12 }}>
                Mode RR: <strong>{parsed.rr_mode || "-"}</strong>
              </span>
            </div>
            {parsed.normalized_text ? (
              <p style={{ margin: 0, fontWeight: 700, fontSize: 15 }}>{parsed.normalized_text}</p>
            ) : null}
            <div className="parser-summary-grid">
              <div className="parser-metric">
                <span>Arah</span>
                <strong>{cls?.action || "-"}</strong>
              </div>
              <div className="parser-metric">
                <span>Simbol</span>
                <strong>{parsed.symbol || cls?.symbol || "-"}</strong>
              </div>
              <div className="parser-metric">
                <span>Harga Entry</span>
                <strong>{entryDisplay}</strong>
              </div>
              <div className="parser-metric">
                <span>Order Type</span>
                <strong>{cls?.order_type || "-"}</strong>
              </div>
              <div className="parser-metric">
                <span>Alasan</span>
                <strong style={{ fontSize: 13 }}>{parsed.validation_reason || cls?.reason || "-"}</strong>
              </div>
            </div>
          </div>
        ) : (
          <p className="muted" aria-live="polite">{result}</p>
        )}
        <details className="parser-raw-details">
          <summary>Lihat JSON teknis</summary>
          <pre id="result">{result}</pre>
        </details>
      </section>
    </main>
  );
}
