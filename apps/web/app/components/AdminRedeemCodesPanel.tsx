"use client";

import { FormEvent, useCallback, useEffect, useState } from "react";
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
    hour: "2-digit",
    minute: "2-digit",
  }).format(d);
}

type RedeemCodeItem = {
  id: number;
  code: string;
  plan: string;
  rental_days: number;
  max_uses: number;
  used_count: number;
  expires_at: string | null;
  expired: boolean;
  exhausted: boolean;
  active: boolean;
  note: string;
  created_at: string;
};

export function AdminRedeemCodesPanel() {
  const [items, setItems] = useState<RedeemCodeItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [statusMsg, setStatusMsg] = useState("");
  const [statusError, setStatusError] = useState(false);
  const [copiedId, setCopiedId] = useState<number | null>(null);

  const [code, setCode] = useState("");
  const [rentalDays, setRentalDays] = useState("30");
  const [maxUses, setMaxUses] = useState("1");
  const [expiresAt, setExpiresAt] = useState("");
  const [note, setNote] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const data = await apiRequest<{ items?: RedeemCodeItem[] }>("admin/redeem-codes");
      setItems(Array.isArray(data.items) ? data.items : []);
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : "Gagal memuat daftar kode redeem.");
      setStatusError(true);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreate = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setStatusMsg("");
    setStatusError(false);
    try {
      const created = await apiRequest<{ code: string; rental_days: number }>("admin/redeem-codes", {
        method: "POST",
        body: JSON.stringify({
          code: code.trim(),
          rental_days: Number(rentalDays) || 30,
          max_uses: Number(maxUses) || 1,
          expires_at: expiresAt.trim(),
          note: note.trim(),
        }),
      });
      setCode("");
      setNote("");
      setExpiresAt("");
      setStatusMsg(`Kode redeem ${created.code} (${created.rental_days} hari gratis) berhasil dibuat.`);
      await load();
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : "Gagal membuat kode redeem.");
      setStatusError(true);
    } finally {
      setBusy(false);
    }
  };

  const handleToggleActive = async (item: RedeemCodeItem) => {
    setBusy(true);
    setStatusMsg("");
    setStatusError(false);
    try {
      await apiRequest(`admin/redeem-codes/${item.id}`, {
        method: "PUT",
        body: JSON.stringify({ active: !item.active }),
      });
      setStatusMsg(`Kode ${item.code} ${!item.active ? "diaktifkan" : "dinonaktifkan"}.`);
      await load();
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : "Gagal mengubah status kode.");
      setStatusError(true);
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (item: RedeemCodeItem) => {
    if (!window.confirm(`Hapus kode redeem ${item.code}?`)) return;
    setBusy(true);
    setStatusMsg("");
    setStatusError(false);
    try {
      await apiRequest(`admin/redeem-codes/${item.id}`, { method: "DELETE" });
      setStatusMsg(`Kode ${item.code} berhasil dihapus.`);
      await load();
    } catch (err) {
      setStatusMsg(err instanceof Error ? err.message : "Gagal menghapus kode.");
      setStatusError(true);
    } finally {
      setBusy(false);
    }
  };

  const handleCopy = async (item: RedeemCodeItem) => {
    try {
      await navigator.clipboard.writeText(item.code);
      setCopiedId(item.id);
      window.setTimeout(() => setCopiedId((prev) => (prev === item.id ? null : prev)), 1800);
    } catch {
      /* clipboard blocked */
    }
  };

  return (
    <section id="redeem-codes-admin" className="ea-admin-section">
      <div className="ea-admin-header">
        <div>
          <h2>Kode Redeem Akun Server Gratis</h2>
          <p className="section-help">
            Buat kode redeem untuk memberikan akses akun server MT5 gratis kepada klien. Setelah ditukar, klien tinggal memasukkan password broker MT5 untuk login.
          </p>
        </div>
        <div className="ea-admin-header__actions">
          <button type="button" className="secondary" onClick={() => void load()} disabled={loading || busy}>
            Muat ulang
          </button>
        </div>
      </div>

      {statusMsg ? (
        <p className={`status ea-admin-status${statusError ? " is-error" : ""}`} role="status">
          {statusMsg}
        </p>
      ) : null}

      <form className="settings-block" onSubmit={handleCreate}>
        <h3>Buat Kode Redeem Baru</h3>
        <div className="settings-grid">
          <label>
            Kode Redeem (opsional)
            <input
              type="text"
              value={code}
              onChange={(e) => setCode(e.target.value.toUpperCase())}
              maxLength={48}
              placeholder="Kosongkan untuk auto-generate (ALG-XXXX-XXXX)"
            />
          </label>
          <label>
            Durasi Sewa Gratis (hari)
            <input
              type="number"
              min={1}
              max={3650}
              value={rentalDays}
              onChange={(e) => setRentalDays(e.target.value)}
              required
            />
          </label>
          <label>
            Batas Pemakaian (kuota user)
            <input
              type="number"
              min={1}
              max={100000}
              value={maxUses}
              onChange={(e) => setMaxUses(e.target.value)}
              required
            />
          </label>
          <label>
            Kedaluwarsa Kode (opsional)
            <input
              type="date"
              value={expiresAt}
              onChange={(e) => setExpiresAt(e.target.value)}
            />
          </label>
          <label className="span-2">
            Catatan Admin (opsional)
            <input
              type="text"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              maxLength={240}
              placeholder="Contoh: Promo member baru / giveaway komunitas"
            />
          </label>
        </div>
        <div className="settings-footer">
          <button type="submit" disabled={busy}>
            {busy ? "Membuat…" : "+ Buat Kode Redeem"}
          </button>
        </div>
      </form>

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Kode</th>
              <th>Durasi Gratis</th>
              <th>Terpakai</th>
              <th>Status</th>
              <th>Kedaluwarsa</th>
              <th>Catatan</th>
              <th>Aksi</th>
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr>
                <td colSpan={7} className="empty-cell">Memuat daftar kode redeem…</td>
              </tr>
            ) : items.length === 0 ? (
              <tr>
                <td colSpan={7} className="empty-cell">Belum ada kode redeem. Buat kode baru di atas.</td>
              </tr>
            ) : (
              items.map((item) => {
                const statusLabel = !item.active
                  ? "Nonaktif"
                  : item.expired
                    ? "Kedaluwarsa"
                    : item.exhausted
                      ? "Habis"
                      : "Aktif";
                const statusTone =
                  statusLabel === "Aktif"
                    ? "tone-pos"
                    : statusLabel === "Nonaktif"
                      ? "tone-muted"
                      : "tone-warn";
                return (
                  <tr key={item.id}>
                    <td>
                      <strong><code>{item.code}</code></strong>
                    </td>
                    <td className="num">{item.rental_days} hari</td>
                    <td className="num">{item.used_count} / {item.max_uses}</td>
                    <td>
                      <span className={`pill ${statusTone}`}>{statusLabel}</span>
                    </td>
                    <td>{item.expires_at ? formatWibDate(item.expires_at) : "Tanpa batas"}</td>
                    <td>{item.note || "—"}</td>
                    <td>
                      <div className="ea-admin-item__actions">
                        <button type="button" className="secondary" onClick={() => void handleCopy(item)}>
                          {copiedId === item.id ? "Tersalin" : "Salin"}
                        </button>
                        <button
                          type="button"
                          className="secondary"
                          disabled={busy}
                          onClick={() => void handleToggleActive(item)}
                        >
                          {item.active ? "Nonaktifkan" : "Aktifkan"}
                        </button>
                        <button
                          type="button"
                          className="secondary ea-btn-danger"
                          disabled={busy}
                          onClick={() => void handleDelete(item)}
                        >
                          Hapus
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </section>
  );
}
