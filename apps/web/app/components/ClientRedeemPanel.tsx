"use client";

import { FormEvent, useState } from "react";
import { apiRequest } from "../lib/api";

export function ClientRedeemPanel({ onRedeemed }: { onRedeemed: () => void }) {
  const [code, setCode] = useState("");
  const [label, setLabel] = useState("");
  const [server, setServer] = useState("");
  const [login, setLogin] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [isError, setIsError] = useState(false);

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setMessage("");
    setIsError(false);
    try {
      const resp = await apiRequest<{ message?: string }>("mt5/redeem", {
        method: "POST",
        body: JSON.stringify({
          code: code.trim().toUpperCase(),
          label: label.trim() || "Akun Server Gratis",
          server: server.trim(),
          login: login.trim(),
        }),
      });
      setCode("");
      setLabel("");
      setServer("");
      setLogin("");
      setMessage(
        resp.message ||
          "Kode redeem berhasil ditukar! Akun server gratis sudah aktif — masukkan password broker di kartu akun di bawah untuk login."
      );
      onRedeemed();
    } catch (err) {
      setMessage(err instanceof Error ? err.message : "Kode redeem tidak dapat ditukarkan.");
      setIsError(true);
    } finally {
      setBusy(false);
    }
  };

  return (
    <section id="redeem-code-section" className="redeem-panel">
      <div className="ea-admin-header">
        <div>
          <span className="eyebrow">KODE REDEEM</span>
          <h2>Tukar Kode Redeem — Akun Server Gratis</h2>
          <p className="section-help">
            Punya kode redeem dari Algentra Capital? Tukarkan di sini untuk langsung mendapatkan akun server MT5 gratis. Setelah berhasil, Anda tinggal memasukkan password broker pada kartu akun untuk mulai login &amp; menjalankan EA.
          </p>
        </div>
      </div>

      <form className="redeem-grid" onSubmit={handleSubmit}>
        <label>
          Kode Redeem
          <input
            type="text"
            value={code}
            onChange={(e) => setCode(e.target.value.toUpperCase())}
            placeholder="Contoh: ALG-XXXX-XXXX"
            maxLength={48}
            required
          />
        </label>
        <label>
          Nama Akun (Label)
          <input
            type="text"
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder="Contoh: Akun EA Gratis 1"
            maxLength={80}
            required
          />
        </label>
        <label>
          Server Broker MT5
          <input
            type="text"
            value={server}
            onChange={(e) => setServer(e.target.value)}
            placeholder="Contoh: Exness-MT5Trial6"
            maxLength={128}
            required
          />
        </label>
        <label>
          Nomor Login MT5
          <input
            type="text"
            inputMode="numeric"
            pattern="[0-9]+"
            value={login}
            onChange={(e) => setLogin(e.target.value.replace(/[^0-9]/g, ""))}
            placeholder="Contoh: 414582948"
            maxLength={32}
            required
          />
        </label>
        <div className="redeem-grid__actions">
          <button type="submit" disabled={busy}>
            {busy ? "Menukarkan…" : "Tukar Kode Redeem"}
          </button>
        </div>
      </form>

      {message ? (
        <p className={`status${isError ? " tone-neg" : " tone-pos"}`} role="status" style={{ marginTop: "12px", marginBottom: 0 }}>
          {message}
        </p>
      ) : null}
    </section>
  );
}
