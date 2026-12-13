"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { apiRequest } from "../lib/api";

type EAInputOption = { value: string; label: string };
type EAInput = {
  name: string;
  type: string;
  default: string;
  comment: string;
  group?: string;
  options?: EAInputOption[];
};
type ParamsResponse = {
  custom_ea_name: string;
  inputs: EAInput[];
  params: Record<string, string>;
  free_form: boolean;
  paused: boolean;
};

const INT_TYPES = new Set(["int", "uint", "long", "ulong", "short", "ushort", "char", "uchar"]);
const FLOAT_TYPES = new Set(["double", "float"]);

function optionLabelFor(options: EAInputOption[], value: string): string {
  const found = options.find((opt) => opt.value === value);
  return found ? found.label : value;
}

type Row = { name: string; value: string; group?: string; type?: string };

function guessTypeFromValue(value: string): string {
  const lower = value.toLowerCase();
  if (lower === "true" || lower === "false") return "bool";
  if (/^[+-]?\d+$/.test(value)) return "int";
  if (/^[+-]?\d+\.\d+$/.test(value)) return "double";
  return "string";
}

function isDividerText(value: string): boolean {
  const v = value.trim();
  if (v.length < 6) return false;
  return (
    (v.startsWith("===") && v.endsWith("===")) ||
    (v.startsWith("---") && v.endsWith("---")) ||
    (v.startsWith("***") && v.endsWith("***"))
  );
}

function parseSetPreset(text: string): Row[] {
  const rows: Row[] = [];
  const seen = new Set<string>();
  let currentGroup = "";
  for (const rawLine of text.replace(/^\uFEFF/, "").split(/\r?\n/)) {
    const trimmed = rawLine.trim();
    if (!trimmed) continue;
    if (trimmed.startsWith(";")) {
      const title = trimmed.replace(/^;+/, "").replace(/^[\s=\-_*#]+|[\s=\-_*#]+$/g, "").trim();
      if (title && !title.toLowerCase().startsWith("saved") && title.length <= 100) {
        currentGroup = title;
      }
      continue;
    }
    const separator = trimmed.indexOf("=");
    if (separator < 1) continue;
    const name = trimmed.slice(0, separator).trim();
    if (!/^[A-Za-z_][A-Za-z0-9_]{0,63}$/.test(name) || seen.has(name)) continue;
    const value = (trimmed.slice(separator + 1).split("||", 1)[0] ?? "").trim();
    if (value.length > 256 || rows.length >= 200) continue;
    if (isDividerText(value)) {
      const title = value.replace(/^[\s=\-_*#]+|[\s=\-_*#]+$/g, "").trim();
      if (title) currentGroup = title;
      continue;
    }
    seen.add(name);
    rows.push({ name, value, group: currentGroup, type: guessTypeFromValue(value) });
  }
  return rows;
}

type InputGroupBucket = {
  title: string;
  items: EAInput[];
};

function cleanGroupLabel(raw?: string): string {
  const trimmed = (raw ?? "").trim();
  const stripped = trimmed.replace(/^[\s=\-_*#]+|[\s=\-_*#]+$/g, "").trim();
  return stripped || trimmed;
}

function groupEAInputs(inputs: EAInput[]): InputGroupBucket[] {
  const hasNamedGroup = inputs.some((item) => Boolean(cleanGroupLabel(item.group)));
  if (!hasNamedGroup) {
    return inputs.length > 0 ? [{ title: "", items: inputs }] : [];
  }
  const buckets: InputGroupBucket[] = [];
  for (const item of inputs) {
    const title = cleanGroupLabel(item.group) || "Pengaturan Umum";
    const last = buckets[buckets.length - 1];
    if (last && last.title === title) {
      last.items.push(item);
    } else {
      buckets.push({ title, items: [item] });
    }
  }
  return buckets;
}

export function CustomEAParamsPanel({ accountId }: { accountId: string }) {
  const [data, setData] = useState<ParamsResponse | null>(null);
  const [values, setValues] = useState<Record<string, string>>({});
  const [rows, setRows] = useState<Row[]>([]);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [checking, setChecking] = useState(false);
  const paramsEdited = useRef(false);

  const load = useCallback(async (showSpinner = false) => {
    if (showSpinner) setChecking(true);
    try {
      const response = await apiRequest<ParamsResponse>(`mt5/accounts/${encodeURIComponent(accountId)}/custom-ea/params`);
      setData(response);
      setValues(response.params);
      setRows(Object.entries(response.params).map(([name, value]) => ({ name, value })));
      if (showSpinner) {
        setMessage(
          response.free_form
            ? "Parameter .ex5 masih dibaca worker. Tunggu sebentar atau impor file .set langsung."
            : `${response.inputs.length} parameter EA berhasil dimuat.`
        );
      } else {
        setMessage("");
      }
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Parameter EA tidak dapat dimuat.");
    } finally {
      if (showSpinner) setChecking(false);
    }
  }, [accountId]);

  useEffect(() => { void load(); }, [load]);

  useEffect(() => {
    if (!data?.free_form || paramsEdited.current) return;
    let cancelled = false;
    let requestBusy = false;
    const timer = window.setInterval(() => {
      if (cancelled || document.hidden || requestBusy || paramsEdited.current) return;
      requestBusy = true;
      void apiRequest<ParamsResponse>(`mt5/accounts/${encodeURIComponent(accountId)}/custom-ea/params`)
        .then((response) => {
          if (cancelled || response.free_form || paramsEdited.current) return;
          setData(response);
          setValues(response.params);
          setRows(Object.entries(response.params).map(([name, value]) => ({ name, value })));
          setMessage(`${response.inputs.length} parameter EA terdeteksi dan dimuat otomatis.`);
        })
        .catch(() => {})
        .finally(() => { requestBusy = false; });
    }, 8_000);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [accountId, data?.free_form]);

  const groupedInputs = useMemo(() => groupEAInputs(data?.inputs ?? []), [data?.inputs]);
  const isEx5 = (data?.custom_ea_name ?? "").toLowerCase().endsWith(".ex5");

  const save = async () => {
    if (!data) return;
    const params: Record<string, string> = {};
    const body: { params: Record<string, string>; inputs?: EAInput[] } = { params };
    if (data.free_form) {
      const schema: EAInput[] = [];
      for (const row of rows) {
        const trimmedName = row.name.trim();
        if (!trimmedName) continue;
        params[trimmedName] = row.value;
        schema.push({
          name: trimmedName,
          type: row.type || guessTypeFromValue(row.value),
          default: row.value,
          comment: "",
          group: row.group || "",
        });
      }
      if (schema.length > 0) body.inputs = schema;
    } else {
      // Nilai kosong berarti memakai default bawaan EA.
      for (const [name, value] of Object.entries(values)) if (value !== "") params[name] = value;
    }
    setBusy(true);
    setMessage("");
    try {
      await apiRequest(`mt5/accounts/${encodeURIComponent(accountId)}/custom-ea/params`, {
        method: "PUT",
        body: JSON.stringify(body),
      });
      paramsEdited.current = false;
      setMessage("Parameter tersimpan. Terminal akan dimulai ulang otomatis untuk memakai nilai baru.");
      await load();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Parameter EA gagal disimpan.");
    } finally {
      setBusy(false);
    }
  };

  const setPaused = async (paused: boolean) => {
    setBusy(true);
    setMessage("");
    try {
      await apiRequest(`mt5/accounts/${encodeURIComponent(accountId)}/custom-ea/paused`, { method: "PUT", body: JSON.stringify({ paused }) });
      setMessage(paused ? "EA sendiri dijeda." : "EA sendiri akan dijalankan oleh worker.");
      await load();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Status EA gagal disimpan.");
    } finally {
      setBusy(false);
    }
  };

  const resetDefaults = () => {
    paramsEdited.current = true;
    setValues({});
    setMessage("Semua kolom dikosongkan ke nilai default EA. Tekan Simpan parameter untuk menerapkan.");
  };

  const importPreset = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.currentTarget.files?.[0];
    event.currentTarget.value = "";
    if (!file) return;
    if (file.size > 256 * 1024) {
      setMessage("File .set terlalu besar (maksimum 256 KB).");
      return;
    }
    try {
      const bytes = new Uint8Array(await file.arrayBuffer());
      let text: string;
      if (bytes[0] === 0xff && bytes[1] === 0xfe) text = new TextDecoder("utf-16le").decode(bytes.subarray(2));
      else if (bytes[0] === 0xfe && bytes[1] === 0xff) text = new TextDecoder("utf-16be").decode(bytes.subarray(2));
      else if (bytes.length > 3 && bytes[1] === 0 && bytes[3] === 0) text = new TextDecoder("utf-16le").decode(bytes);
      else text = new TextDecoder("utf-8").decode(bytes);
      const imported = parseSetPreset(text);
      if (!imported.length) {
        setMessage("Tidak ada parameter yang terbaca. Simpan file .set dari tab Inputs EA di MT5 lalu coba lagi.");
        return;
      }
      paramsEdited.current = true;
      if (data && !data.free_form) {
        const knownNames = new Set(data.inputs.map((i) => i.name));
        let matched = 0;
        const nextValues = { ...values };
        for (const row of imported) {
          if (knownNames.has(row.name)) {
            nextValues[row.name] = row.value;
            matched++;
          }
        }
        setValues(nextValues);
        setMessage(`${matched} dari ${imported.length} parameter cocok dari ${file.name}. Tekan Simpan parameter untuk menerapkan.`);
      } else {
        setRows(imported);
        setMessage(`${imported.length} parameter berhasil dimuat dari ${file.name}. Tekan Simpan parameter untuk menerapkannya.`);
      }
    } catch {
      setMessage("File .set tidak dapat dibaca.");
    }
  };

  const renderField = (input: EAInput) => {
    const currentValue = values[input.name] ?? "";
    const hasOptions = Array.isArray(input.options) && input.options.length > 0;
    const lowerType = input.type.toLowerCase();
    const isInt = INT_TYPES.has(lowerType);
    const isFloat = FLOAT_TYPES.has(lowerType);
    return (
      <label key={input.name} className="ea-params__field">
        <span className="ea-params__name">
          {input.comment || input.name}
          <small>{input.comment ? `${input.name} · ` : ""}{input.type}</small>
        </span>
        {hasOptions ? (
          <select
            value={currentValue}
            onChange={(event) => {
              const value = event.currentTarget.value;
              paramsEdited.current = true;
              setValues((current) => ({ ...current, [input.name]: value }));
            }}
          >
            <option value="">
              Default{input.default !== "" ? ` (${optionLabelFor(input.options!, input.default)})` : ""}
            </option>
            {input.options!.map((opt) => (
              <option key={`${input.name}-${opt.value}-${opt.label}`} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        ) : (
          <input
            type={isInt || isFloat ? "number" : "text"}
            step={isInt ? "1" : isFloat ? "any" : undefined}
            value={currentValue}
            placeholder={input.default}
            maxLength={256}
            onChange={(event) => {
              const value = event.currentTarget.value;
              paramsEdited.current = true;
              setValues((current) => ({ ...current, [input.name]: value }));
            }}
          />
        )}
      </label>
    );
  };

  return (
    <main className="page-shell dashboard-page account-page" id="main-content" tabIndex={-1}>
      <section className="panel section ea-params">
        <div className="ea-params__head">
          <span className="eyebrow">EA sendiri</span>
          <h2>Parameter EA</h2>
          {data?.custom_ea_name ? <p className="ea-params__file">{data.custom_ea_name}</p> : null}
          {data ? (
            <span className={`ea-params__state${data.paused ? " ea-params__state--paused" : ""}`}>
              {data.paused ? "Dijeda" : "Berjalan"}
            </span>
          ) : null}
        </div>
        <p className="muted ea-params__hint">
          Kosongkan kolom untuk memakai nilai default EA. {data?.paused ? "EA sedang dijeda; simpan parameter lalu tekan Jalankan EA." : "Perubahan akan memulai ulang terminal akun ini."}
        </p>

        {data ? (
          <div className="ea-params__toolbar">
            <label className="secondary ea-params__import">
              Impor file .set
              <input type="file" accept=".set,text/plain" onChange={(event) => void importPreset(event)} />
            </label>
            {!data.free_form ? (
              <button type="button" className="secondary" onClick={resetDefaults}>
                Reset default
              </button>
            ) : (
              <button type="button" className="secondary" disabled={checking} aria-busy={checking} onClick={() => void load(true)}>
                {checking ? "Mengecek…" : "Cek ulang parameter"}
              </button>
            )}
          </div>
        ) : null}

        {data && !data.free_form && (
          <div className="ea-params__groups">
            {groupedInputs.map((bucket, idx) =>
              bucket.title ? (
                <div key={`${bucket.title}-${idx}`} className="ea-params__group-card">
                  <div className="ea-params__group-bar">
                    <h3>{bucket.title}</h3>
                    <span className="ea-params__group-count">{bucket.items.length} parameter</span>
                  </div>
                  <div className="ea-params__group-body">
                    <div className="ea-params__grid">{bucket.items.map(renderField)}</div>
                  </div>
                </div>
              ) : (
                <div key={`ungrouped-${idx}`} className="ea-params__grid">
                  {bucket.items.map(renderField)}
                </div>
              )
            )}
          </div>
        )}

        {data?.free_form && (
          <div className="ea-params__manual">
            <div className="ea-params__ex5-banner">
              <strong>{isEx5 ? "File .ex5 terdeteksi — membaca daftar parameter…" : "Daftar parameter belum tersedia"}</strong>
              <p className="muted">
                Worker sedang membaca daftar input otomatis dari MT5 (halaman ini memeriksa tiap 8 detik). Kamu juga bisa langsung mengimpor file <code>.set</code> dari MT5 atau menambah parameter manual di bawah.
              </p>
            </div>
            {rows.map((row, index) => (
              <div className="ea-params__row" key={index}>
                <input
                  aria-label="Nama parameter"
                  placeholder="NamaParameter"
                  maxLength={64}
                  value={row.name}
                  onChange={(event) => {
                    paramsEdited.current = true;
                    const name = event.currentTarget.value;
                    setRows((current) => current.map((item, i) => (i === index ? { ...item, name } : item)));
                  }}
                />
                <input
                  aria-label="Nilai parameter"
                  placeholder="Nilai"
                  maxLength={256}
                  value={row.value}
                  onChange={(event) => {
                    paramsEdited.current = true;
                    const value = event.currentTarget.value;
                    setRows((current) => current.map((item, i) => (i === index ? { ...item, value } : item)));
                  }}
                />
                <button
                  type="button"
                  className="secondary"
                  onClick={() => {
                    paramsEdited.current = true;
                    setRows((current) => current.filter((_, i) => i !== index));
                  }}
                >
                  Hapus
                </button>
              </div>
            ))}
            <button
              type="button"
              className="secondary ea-params__add"
              onClick={() => {
                paramsEdited.current = true;
                setRows((current) => [...current, { name: "", value: "" }]);
              }}
            >
              + Tambah parameter
            </button>
          </div>
        )}

        <div className="ea-params__actions">
          <button type="button" disabled={busy || !data} onClick={() => void save()}>
            {busy ? "Menyimpan…" : "Simpan parameter"}
          </button>
          {data ? (
            <button type="button" className="secondary" disabled={busy} onClick={() => void setPaused(!data.paused)}>
              {data.paused ? "Jalankan EA" : "Pause EA"}
            </button>
          ) : null}
          <a className="ea-params__back" href="/account">← Kembali ke akun</a>
        </div>
        {message ? <p className="status" role="status">{message}</p> : null}
      </section>
    </main>
  );
}
