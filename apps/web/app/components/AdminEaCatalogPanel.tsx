"use client";

import { ChangeEvent, FormEvent, useCallback, useEffect, useState } from "react";
import { apiRequest, apiUpload } from "../lib/api";
import type { EaCatalogItem } from "./EaCatalogPage";

type FormState = {
  name: string;
  tagline: string;
  badge: string;
  strategy_type: string;
  symbol: string;
  timeframe: string;
  risk_level: string;
  min_deposit: string;
  description: string;
  highlightsText: string;
  backtest_period: string;
  backtest_net_profit: string;
  backtest_winrate: string;
  backtest_drawdown: string;
  backtest_profit_factor: string;
  backtest_total_trades: string;
  backtest_notes: string;
  backtest_image: string;
  ea_default_params: string;
  is_published: boolean;
  sort_order: string;
};

const EMPTY_FORM: FormState = {
  name: "",
  tagline: "",
  badge: "",
  strategy_type: "Scalping",
  symbol: "XAUUSD",
  timeframe: "M15",
  risk_level: "MEDIUM",
  min_deposit: "$100",
  description: "",
  highlightsText: "",
  backtest_period: "",
  backtest_net_profit: "",
  backtest_winrate: "",
  backtest_drawdown: "",
  backtest_profit_factor: "",
  backtest_total_trades: "",
  backtest_notes: "",
  backtest_image: "",
  ea_default_params: "",
  is_published: true,
  sort_order: "0",
};

function toFormState(item: EaCatalogItem): FormState {
  return {
    name: item.name,
    tagline: item.tagline,
    badge: item.badge,
    strategy_type: item.strategy_type,
    symbol: item.symbol,
    timeframe: item.timeframe,
    risk_level: item.risk_level || "MEDIUM",
    min_deposit: item.min_deposit,
    description: item.description,
    highlightsText: (item.highlights || []).join("\n"),
    backtest_period: item.backtest_period,
    backtest_net_profit: item.backtest_net_profit,
    backtest_winrate: item.backtest_winrate,
    backtest_drawdown: item.backtest_drawdown,
    backtest_profit_factor: item.backtest_profit_factor,
    backtest_total_trades: item.backtest_total_trades,
    backtest_notes: item.backtest_notes,
    backtest_image: item.backtest_image,
    ea_default_params: item.ea_default_params || "",
    is_published: item.is_published,
    sort_order: String(item.sort_order ?? 0),
  };
}

export function AdminEaCatalogPanel() {
  const [items, setItems] = useState<EaCatalogItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [form, setForm] = useState<FormState>(EMPTY_FORM);
  const [eaFile, setEaFile] = useState<File | null>(null);
  const [currentEaFileName, setCurrentEaFileName] = useState("");
  const [saving, setSaving] = useState(false);
  const [busyId, setBusyId] = useState<number | null>(null);
  const [message, setMessage] = useState("");
  const [isError, setIsError] = useState(false);

  const loadItems = useCallback(async () => {
    setLoading(true);
    try {
      const res = await apiRequest<{ items?: EaCatalogItem[] }>("admin/ea-catalog");
      setItems(Array.isArray(res.items) ? res.items : []);
    } catch (reason) {
      setIsError(true);
      setMessage(reason instanceof Error ? reason.message : "Gagal memuat catalog EA.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadItems();
  }, [loadItems]);

  function openCreate() {
    setEditingId(null);
    setForm({ ...EMPTY_FORM, sort_order: String(items.length + 1) });
    setEaFile(null);
    setCurrentEaFileName("");
    setMessage("");
    setIsError(false);
    setEditorOpen(true);
  }

  function openEdit(item: EaCatalogItem) {
    setEditingId(item.id);
    setForm(toFormState(item));
    setEaFile(null);
    setCurrentEaFileName(item.has_ea_file ? item.ea_file_name : "");
    setMessage("");
    setIsError(false);
    setEditorOpen(true);
  }

  function closeEditor() {
    setEditorOpen(false);
    setEditingId(null);
    setForm(EMPTY_FORM);
    setEaFile(null);
    setCurrentEaFileName("");
  }

  async function handleUploadEaFileNow() {
    if (editingId === null || !eaFile) return;
    setSaving(true);
    setMessage("");
    setIsError(false);
    try {
      const fileForm = new FormData();
      fileForm.append("ea", eaFile);
      const updated = await apiUpload<{ ea_file_name?: string }>(`admin/ea-catalog/${editingId}/file`, fileForm);
      setCurrentEaFileName(updated.ea_file_name || eaFile.name);
      setEaFile(null);
      setMessage(`File EA "${updated.ea_file_name || eaFile.name}" berhasil diunggah.`);
      await loadItems();
    } catch (reason) {
      setIsError(true);
      setMessage(`Gagal mengunggah file EA: ${reason instanceof Error ? reason.message : "unknown"}`);
    } finally {
      setSaving(false);
    }
  }

  async function handleRemoveEaFile() {
    if (editingId === null) return;
    if (!window.confirm(`Hapus file EA "${currentEaFileName}" dari item catalog ini?`)) return;
    setSaving(true);
    setMessage("");
    setIsError(false);
    try {
      await apiRequest(`admin/ea-catalog/${editingId}/file`, { method: "DELETE" });
      setCurrentEaFileName("");
      setEaFile(null);
      setMessage("File EA berhasil dihapus.");
      await loadItems();
    } catch (reason) {
      setIsError(true);
      setMessage(`Gagal menghapus file EA: ${reason instanceof Error ? reason.message : "unknown"}`);
    } finally {
      setSaving(false);
    }
  }

  function handleImageUpload(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    if (!file) return;
    if (!file.type.startsWith("image/")) {
      setIsError(true);
      setMessage("File harus berupa gambar (PNG, JPG, WebP, atau GIF).");
      return;
    }
    if (file.size > 2 * 1024 * 1024) {
      setIsError(true);
      setMessage("Ukuran gambar backtest maksimal 2 MB.");
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === "string") {
        setForm((prev) => ({ ...prev, backtest_image: reader.result as string }));
        setMessage("");
        setIsError(false);
      }
    };
    reader.readAsDataURL(file);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    setMessage("");
    setIsError(false);
    try {
      const highlights = form.highlightsText
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter(Boolean);
      const payload = {
        name: form.name.trim(),
        tagline: form.tagline.trim(),
        badge: form.badge.trim(),
        strategy_type: form.strategy_type.trim() || "Scalping",
        symbol: form.symbol.trim() || "XAUUSD",
        timeframe: form.timeframe.trim() || "M15",
        risk_level: form.risk_level,
        min_deposit: form.min_deposit.trim(),
        description: form.description.trim(),
        highlights,
        backtest_period: form.backtest_period.trim(),
        backtest_net_profit: form.backtest_net_profit.trim(),
        backtest_winrate: form.backtest_winrate.trim(),
        backtest_drawdown: form.backtest_drawdown.trim(),
        backtest_profit_factor: form.backtest_profit_factor.trim(),
        backtest_total_trades: form.backtest_total_trades.trim(),
        backtest_notes: form.backtest_notes.trim(),
        backtest_image: form.backtest_image.trim(),
        ea_default_params: form.ea_default_params.trim(),
        is_published: form.is_published,
        sort_order: Number.isFinite(Number(form.sort_order)) ? Math.trunc(Number(form.sort_order)) : 0,
      };
      let savedId = editingId;
      if (editingId !== null) {
        await apiRequest(`admin/ea-catalog/${editingId}`, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
      } else {
        const created = await apiRequest<{ id?: number }>("admin/ea-catalog", {
          method: "POST",
          body: JSON.stringify(payload),
        });
        savedId = typeof created.id === "number" ? created.id : null;
      }
      if (eaFile && savedId !== null) {
        const fileForm = new FormData();
        fileForm.append("ea", eaFile);
        await apiUpload(`admin/ea-catalog/${savedId}/file`, fileForm);
      }
      setMessage(
        editingId !== null
          ? `EA "${payload.name}" berhasil diperbarui.`
          : `EA "${payload.name}" berhasil ditambahkan ke catalog.`
      );
      closeEditor();
      await loadItems();
    } catch (reason) {
      setIsError(true);
      setMessage(`Gagal menyimpan EA: ${reason instanceof Error ? reason.message : "unknown"}`);
    } finally {
      setSaving(false);
    }
  }

  async function handleTogglePublish(item: EaCatalogItem) {
    setBusyId(item.id);
    setMessage("");
    setIsError(false);
    try {
      await apiRequest(`admin/ea-catalog/${item.id}`, {
        method: "PUT",
        body: JSON.stringify({
          name: item.name,
          tagline: item.tagline,
          badge: item.badge,
          strategy_type: item.strategy_type,
          symbol: item.symbol,
          timeframe: item.timeframe,
          risk_level: item.risk_level,
          min_deposit: item.min_deposit,
          description: item.description,
          highlights: item.highlights,
          backtest_period: item.backtest_period,
          backtest_net_profit: item.backtest_net_profit,
          backtest_winrate: item.backtest_winrate,
          backtest_drawdown: item.backtest_drawdown,
          backtest_profit_factor: item.backtest_profit_factor,
          backtest_total_trades: item.backtest_total_trades,
          backtest_notes: item.backtest_notes,
          backtest_image: item.backtest_image,
          ea_default_params: item.ea_default_params || "",
          is_published: !item.is_published,
          sort_order: item.sort_order,
        }),
      });
      setMessage(
        !item.is_published
          ? `EA "${item.name}" sekarang tampil di catalog publik.`
          : `EA "${item.name}" disembunyikan (Draft).`
      );
      await loadItems();
    } catch (reason) {
      setIsError(true);
      setMessage(`Gagal mengubah status EA: ${reason instanceof Error ? reason.message : "unknown"}`);
    } finally {
      setBusyId(null);
    }
  }

  async function handleDelete(item: EaCatalogItem) {
    if (!window.confirm(`Hapus Expert Advisor "${item.name}" dari catalog?`)) return;
    setBusyId(item.id);
    setMessage("");
    setIsError(false);
    try {
      await apiRequest(`admin/ea-catalog/${item.id}`, { method: "DELETE" });
      if (editingId === item.id) closeEditor();
      setMessage(`EA "${item.name}" berhasil dihapus.`);
      await loadItems();
    } catch (reason) {
      setIsError(true);
      setMessage(`Gagal menghapus EA: ${reason instanceof Error ? reason.message : "unknown"}`);
    } finally {
      setBusyId(null);
    }
  }

  return (
    <section id="ea-catalog-admin" className="ea-admin-section">
      <div className="ea-admin-header">
        <div>
          <h2>Catalog Expert Advisor</h2>
          <p className="field-help">
            Tambah, edit, publikasikan, atau hapus daftar Expert Advisor beserta penjelasan dan
            hasil backtest yang tampil di halaman publik.
          </p>
        </div>
        <div className="ea-admin-header__actions">
          <a className="secondary ea-card__link" href="/ea-catalog" target="_blank" rel="noopener noreferrer">
            Lihat Catalog Publik ↗
          </a>
          <button type="button" onClick={openCreate}>
            + Tambah EA
          </button>
        </div>
      </div>

      {message && (
        <p className={`status ea-admin-status${isError ? " is-error" : ""}`} role="status">
          {message}
        </p>
      )}

      {editorOpen && (
        <form className="settings-block ea-admin-form" onSubmit={(event) => void handleSubmit(event)}>
          <div className="ea-admin-form__head">
            <h3>{editingId !== null ? "Edit Expert Advisor" : "Tambah Expert Advisor Baru"}</h3>
            <button type="button" className="secondary" onClick={closeEditor}>
              Tutup form
            </button>
          </div>

          <div className="settings-grid">
            <label>
              Nama EA *
              <input
                type="text"
                required
                maxLength={160}
                placeholder="Contoh: Algentra XAU Precision AI"
                value={form.name}
                onChange={(e) => setForm((prev) => ({ ...prev, name: e.target.value }))}
              />
            </label>
            <label>
              Badge (opsional)
              <input
                type="text"
                maxLength={64}
                placeholder="Contoh: Populer, Terbaru, Stabil"
                value={form.badge}
                onChange={(e) => setForm((prev) => ({ ...prev, badge: e.target.value }))}
              />
            </label>
            <label className="span-2">
              Tagline singkat
              <input
                type="text"
                maxLength={240}
                placeholder="Ringkasan 1 kalimat yang tampil di kartu catalog"
                value={form.tagline}
                onChange={(e) => setForm((prev) => ({ ...prev, tagline: e.target.value }))}
              />
            </label>
            <label>
              Jenis Strategi
              <input
                type="text"
                maxLength={80}
                placeholder="Contoh: Scalping, Breakout, Trend Following"
                value={form.strategy_type}
                onChange={(e) => setForm((prev) => ({ ...prev, strategy_type: e.target.value }))}
              />
            </label>
            <label>
              Symbol / Pair
              <input
                type="text"
                maxLength={64}
                placeholder="Contoh: XAUUSD"
                value={form.symbol}
                onChange={(e) => setForm((prev) => ({ ...prev, symbol: e.target.value }))}
              />
            </label>
            <label>
              Timeframe
              <input
                type="text"
                maxLength={32}
                placeholder="Contoh: M15, H1"
                value={form.timeframe}
                onChange={(e) => setForm((prev) => ({ ...prev, timeframe: e.target.value }))}
              />
            </label>
            <label>
              Tingkat Risiko
              <select
                value={form.risk_level}
                onChange={(e) => setForm((prev) => ({ ...prev, risk_level: e.target.value }))}
              >
                <option value="LOW">LOW (Risiko Rendah)</option>
                <option value="MEDIUM">MEDIUM (Risiko Menengah)</option>
                <option value="HIGH">HIGH (Risiko Tinggi)</option>
              </select>
            </label>
            <label>
              Minimal Deposit
              <input
                type="text"
                maxLength={64}
                placeholder="Contoh: $100 atau $200"
                value={form.min_deposit}
                onChange={(e) => setForm((prev) => ({ ...prev, min_deposit: e.target.value }))}
              />
            </label>
            <label>
              Urutan Tampil
              <input
                type="number"
                step="1"
                value={form.sort_order}
                onChange={(e) => setForm((prev) => ({ ...prev, sort_order: e.target.value }))}
              />
            </label>
            <label className="span-2">
              Penjelasan Lengkap EA
              <small className="field-help">Jelaskan cara kerja strategi, manajemen risiko, dan keunggulan EA.</small>
              <textarea
                rows={4}
                maxLength={4000}
                placeholder="Tulis penjelasan lengkap tentang Expert Advisor ini…"
                value={form.description}
                onChange={(e) => setForm((prev) => ({ ...prev, description: e.target.value }))}
              />
            </label>
            <label className="span-2">
              Poin Keunggulan (1 baris = 1 poin)
              <textarea
                rows={4}
                placeholder={"Tanpa martingale agresif\nStop Loss & Take Profit otomatis\nCocok untuk akun Standard maupun Cent"}
                value={form.highlightsText}
                onChange={(e) => setForm((prev) => ({ ...prev, highlightsText: e.target.value }))}
              />
            </label>
          </div>

          <h4 className="ea-admin-subhead">Data Hasil Backtest</h4>
          <div className="settings-grid">
            <label>
              Periode Backtest
              <input
                type="text"
                maxLength={120}
                placeholder="Contoh: Jan 2024 - Des 2025 (24 Bulan)"
                value={form.backtest_period}
                onChange={(e) => setForm((prev) => ({ ...prev, backtest_period: e.target.value }))}
              />
            </label>
            <label>
              Net Profit
              <input
                type="text"
                maxLength={64}
                placeholder="Contoh: +186.4%"
                value={form.backtest_net_profit}
                onChange={(e) => setForm((prev) => ({ ...prev, backtest_net_profit: e.target.value }))}
              />
            </label>
            <label>
              Winrate
              <input
                type="text"
                maxLength={32}
                placeholder="Contoh: 74.2%"
                value={form.backtest_winrate}
                onChange={(e) => setForm((prev) => ({ ...prev, backtest_winrate: e.target.value }))}
              />
            </label>
            <label>
              Max Drawdown
              <input
                type="text"
                maxLength={32}
                placeholder="Contoh: 8.6%"
                value={form.backtest_drawdown}
                onChange={(e) => setForm((prev) => ({ ...prev, backtest_drawdown: e.target.value }))}
              />
            </label>
            <label>
              Profit Factor
              <input
                type="text"
                maxLength={32}
                placeholder="Contoh: 2.34"
                value={form.backtest_profit_factor}
                onChange={(e) => setForm((prev) => ({ ...prev, backtest_profit_factor: e.target.value }))}
              />
            </label>
            <label>
              Total Trade
              <input
                type="text"
                maxLength={32}
                placeholder="Contoh: 618"
                value={form.backtest_total_trades}
                onChange={(e) => setForm((prev) => ({ ...prev, backtest_total_trades: e.target.value }))}
              />
            </label>
            <label className="span-2">
              Catatan Backtest
              <textarea
                rows={3}
                maxLength={2000}
                placeholder="Contoh: Modeling quality 99.9%, modal awal $1,000, spread rata-rata 18 points…"
                value={form.backtest_notes}
                onChange={(e) => setForm((prev) => ({ ...prev, backtest_notes: e.target.value }))}
              />
            </label>
            <label>
              Upload Gambar Hasil Backtest (PNG/JPG/WebP, maks 2MB)
              <input type="file" accept="image/png,image/jpeg,image/webp,image/gif" onChange={handleImageUpload} />
            </label>
            <label>
              Atau URL Gambar Backtest (opsional)
              <input
                type="text"
                placeholder="https://... atau biarkan hasil upload"
                value={form.backtest_image.startsWith("data:image/") ? "" : form.backtest_image}
                onChange={(e) => setForm((prev) => ({ ...prev, backtest_image: e.target.value }))}
              />
            </label>
            {form.backtest_image && (
              <div className="span-2 ea-admin-img-preview">
                <img src={form.backtest_image} alt="Pratinjau backtest" />
                <button
                  type="button"
                  className="secondary"
                  onClick={() => setForm((prev) => ({ ...prev, backtest_image: "" }))}
                >
                  Hapus gambar
                </button>
              </div>
            )}
          </div>

          <h4 className="ea-admin-subhead">File EA (.ex5 / .mq5) &amp; Preset Parameter Otomatis</h4>
          <div className="settings-grid">
            <label className="span-2">
              Upload File EA (.ex5 atau .mq5, maks 10 MB)
              <small className="field-help">
                Jika file EA diunggah, klien bisa langsung memilih dan memasang EA ini ke akun MT5 mereka dengan 1 klik tanpa upload manual.
              </small>
              <input
                type="file"
                accept=".ex5,.mq5,application/octet-stream,text/plain"
                onChange={(e) => setEaFile(e.currentTarget.files?.[0] || null)}
              />
            </label>
            {(currentEaFileName || eaFile) && (
              <div className="span-2 ea-admin-file-bar">
                <span>
                  {eaFile
                    ? editingId !== null
                      ? `File baru siap diunggah: ${eaFile.name}`
                      : `File siap diunggah: ${eaFile.name} (otomatis terunggah saat klik "Tambahkan ke Catalog")`
                    : `File EA terpasang saat ini: ${currentEaFileName}`}
                </span>
                <div className="ea-admin-item__actions">
                  {eaFile && editingId !== null && (
                    <button type="button" disabled={saving} onClick={() => void handleUploadEaFileNow()}>
                      {saving ? "Mengunggah…" : "Unggah File EA"}
                    </button>
                  )}
                  {eaFile && (
                    <button type="button" className="secondary" disabled={saving} onClick={() => setEaFile(null)}>
                      Batal pilih
                    </button>
                  )}
                  {currentEaFileName && !eaFile && editingId !== null && (
                    <button type="button" className="secondary ea-btn-danger" disabled={saving} onClick={() => void handleRemoveEaFile()}>
                      Hapus file EA
                    </button>
                  )}
                </div>
              </div>
            )}
            <label className="span-2">
              Preset Parameter Default (JSON, opsional)
              <small className="field-help">
                Parameter bawaan yang otomatis diterapkan saat klien memasang EA ini (contoh: {"{"}"Lots":"0.01","MaxSpread":"30"{"}"}).
              </small>
              <textarea
                rows={3}
                placeholder={'{"Lots":"0.01","RiskPercent":"1.0"}'}
                value={form.ea_default_params}
                onChange={(e) => setForm((prev) => ({ ...prev, ea_default_params: e.target.value }))}
              />
            </label>
          </div>

          <div className="toggle-list">
            <label className="toggle">
              <input
                type="checkbox"
                checked={form.is_published}
                onChange={(e) => setForm((prev) => ({ ...prev, is_published: e.target.checked }))}
              />
              <span>
                <b>Tampilkan di Catalog Publik</b>
                <small className="field-help">Jika dimatikan, EA disimpan sebagai Draft dan tidak tampil ke pengunjung.</small>
              </span>
            </label>
          </div>

          <div className="settings-footer">
            <button type="submit" disabled={saving}>
              {saving ? "Menyimpan…" : editingId !== null ? "Simpan Perubahan" : "Tambahkan ke Catalog"}
            </button>
            <button type="button" className="secondary" onClick={closeEditor}>
              Batal
            </button>
          </div>
        </form>
      )}

      {loading ? (
        <p className="field-help">Memuat daftar Expert Advisor…</p>
      ) : items.length === 0 ? (
        <div className="ea-catalog-empty">
          <p>Belum ada Expert Advisor di catalog. Klik <b>+ Tambah EA</b> untuk mulai menambahkan.</p>
        </div>
      ) : (
        <div className="ea-admin-list">
          {items.map((item) => (
            <article key={item.id} className="ea-admin-item">
              <div className="ea-admin-item__info">
                <div className="ea-card__chips">
                  <span className={`ea-pub-pill${item.is_published ? " is-live" : ""}`}>
                    {item.is_published ? "Publik" : "Draft"}
                  </span>
                  {item.badge && <span className="ea-badge">{item.badge}</span>}
                  <span className="ea-symbol-chip">
                    {item.symbol} · {item.timeframe}
                  </span>
                  <span className="ea-symbol-chip">{item.risk_level}</span>
                  <span className={`ea-pub-pill${item.has_ea_file ? " is-live" : ""}`}>
                    {item.has_ea_file ? `File: ${item.ea_file_name}` : "Belum ada file .ex5"}
                  </span>
                </div>
                <h3>{item.name}</h3>
                {item.tagline && <p className="field-help">{item.tagline}</p>}
                <div className="ea-admin-item__stats">
                  <span>Strategi: <b>{item.strategy_type}</b></span>
                  <span>Profit: <b>{item.backtest_net_profit || "-"}</b></span>
                  <span>Winrate: <b>{item.backtest_winrate || "-"}</b></span>
                  <span>Max DD: <b>{item.backtest_drawdown || "-"}</b></span>
                  <span>PF: <b>{item.backtest_profit_factor || "-"}</b></span>
                </div>
              </div>
              <div className="ea-admin-item__actions">
                <button type="button" className="secondary" disabled={busyId === item.id} onClick={() => openEdit(item)}>
                  Edit
                </button>
                <button
                  type="button"
                  className="secondary"
                  disabled={busyId === item.id}
                  onClick={() => void handleTogglePublish(item)}
                >
                  {item.is_published ? "Jadikan Draft" : "Publikasikan"}
                </button>
                <button
                  type="button"
                  className="secondary ea-btn-danger"
                  disabled={busyId === item.id}
                  onClick={() => void handleDelete(item)}
                >
                  Hapus
                </button>
              </div>
            </article>
          ))}
        </div>
      )}
    </section>
  );
}
