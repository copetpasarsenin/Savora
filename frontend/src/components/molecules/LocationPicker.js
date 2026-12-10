"use client";

import { useEffect, useId, useState } from "react";
import dynamic from "next/dynamic";
import { INDONESIA_BBOX as BBOX, coordErrors, isInIndonesia, parseCoordPair } from "@/lib/constants";

// Leaflet butuh window: render hanya di browser.
const LocationPickerMap = dynamic(() => import("./LocationPickerMap"), {
  ssr: false,
  loading: () => <div style={{ height: 280, background: "#F3F4F6", borderRadius: 8 }} />,
});

const round6 = (x) => Math.round(x * 1e6) / 1e6;

const toText = (v) => (v ? [String(v.lat), String(v.lon)] : ["", ""]);

const GEO_ERRORS = {
  1: "Izin lokasi ditolak. Aktifkan izin lokasi di browser, atau klik titik toko di peta.",
  2: "Lokasi perangkat tidak dapat ditentukan. Klik titik toko di peta.",
  3: "Waktu habis saat mengambil lokasi. Coba lagi atau klik titik toko di peta.",
};

/**
 * Pemilih titik lokasi: klik peta / geser pin / ketik koordinat / "Gunakan lokasi saya".
 * value: { lat, lon } | null. onChange menerima { lat, lon } (dibulatkan 6 desimal, di dalam bbox Indonesia).
 * onValidityChange(false) selama isi kolom tidak valid atau beda dari pin: induk harus menonaktifkan simpan.
 */
export default function LocationPicker({ value, onChange, onValidityChange, height }) {
  const [error, setError] = useState("");
  const [locating, setLocating] = useState(false);
  const [focusKey, setFocusKey] = useState(0);

  const id = useId();
  const [text, setText] = useState(() => toText(value));
  const [seen, setSeen] = useState(value);

  // value berubah dari luar ketikan (pin, geolokasi, data server): samakan isi kolom.
  if (value !== seen) {
    setSeen(value);
    if (!value || round6(Number(text[0])) !== value.lat || round6(Number(text[1])) !== value.lon) setText(toText(value));
  }

  const fieldErrors = coordErrors(text, value);
  const valid = !fieldErrors.some(Boolean);
  useEffect(() => {
    onValidityChange?.(valid);
  }, [valid, onValidityChange]);

  // Pin ikut pindah begitu kedua angka valid; pesan error baru muncul saat selesai mengetik.
  function type(next) {
    setText(next);
    const [lat, lon] = next.map(Number);
    if (next[0].trim() && next[1].trim() && isInIndonesia(lat, lon)) pick(lat, lon);
  }

  function commit(next) {
    if (!next[0].trim() || !next[1].trim()) return;
    const [lat, lon] = next.map(Number);
    if (!pick(lat, lon)) return;
    // Tampilkan angka yang benar-benar disimpan (dibulatkan 6 desimal).
    setText(toText({ lat: round6(lat), lon: round6(lon) }));
    setFocusKey((k) => k + 1);
  }

  function paste(e) {
    const pair = parseCoordPair(e.clipboardData.getData("text"));
    if (!pair) return;
    e.preventDefault();
    setText(pair);
    commit(pair);
  }

  function pick(lat, lon) {
    if (!isInIndonesia(lat, lon)) {
      setError("Koordinat di luar wilayah Indonesia. Pilih titik di dalam Indonesia.");
      return false;
    }
    setError("");
    onChange({ lat: round6(lat), lon: round6(lon) });
    return true;
  }

  function locateMe() {
    if (typeof navigator === "undefined" || !navigator.geolocation) {
      setError("Browser tidak mendukung geolokasi. Klik titik toko di peta.");
      return;
    }
    setLocating(true);
    setError("");
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setLocating(false);
        if (pick(pos.coords.latitude, pos.coords.longitude)) setFocusKey((k) => k + 1);
      },
      (err) => {
        setLocating(false);
        setError(GEO_ERRORS[err.code] || "Gagal mengambil lokasi. Klik titik toko di peta.");
      },
      { enableHighAccuracy: true, timeout: 10000 }
    );
  }

  return (
    <div>
      <LocationPickerMap value={value} onPick={pick} focusKey={focusKey} height={height} />
      <div style={{ display: "flex", gap: 12, marginTop: 8, flexWrap: "wrap" }}>
        {[
          ["Latitude", BBOX.latMin, BBOX.latMax],
          ["Longitude", BBOX.lonMin, BBOX.lonMax],
        ].map(([label, min, max], i) => (
          <div key={label} style={{ flex: 1, minWidth: 160 }}>
            <label htmlFor={`${id}-${i}`} style={{ display: "block", fontSize: 13, fontWeight: 600, color: "#374151", marginBottom: 4 }}>
              {label} ({min} sampai {max})
            </label>
            <input
              id={`${id}-${i}`}
              type="text"
              value={text[i]}
              onChange={(e) => type(text.map((t, j) => (j === i ? e.target.value : t)))}
              onBlur={() => commit(text)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  commit(text);
                }
              }}
              onPaste={i === 0 ? paste : undefined}
              aria-invalid={Boolean(fieldErrors[i])}
              aria-describedby={fieldErrors[i] ? `${id}-${i}-error` : undefined}
              style={{ width: "100%", padding: "8px 12px", border: "1px solid #D1D5DB", borderRadius: 8, fontSize: 14 }}
            />
            {fieldErrors[i] && (
              <p id={`${id}-${i}-error`} role="alert" style={{ color: "#B91C1C", fontSize: 13, margin: "4px 0 0" }}>
                {fieldErrors[i]}
              </p>
            )}
          </div>
        ))}
      </div>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 12, marginTop: 8, flexWrap: "wrap" }}>
        <span aria-live="polite" style={{ fontSize: 13, color: "#374151", fontFamily: "monospace" }}>
          {value ? `Lat ${value.lat.toFixed(6)}, Lon ${value.lon.toFixed(6)}` : "Belum ada titik. Klik peta atau gunakan lokasi Anda."}
        </span>
        <button
          type="button"
          onClick={locateMe}
          disabled={locating}
          style={{ padding: "8px 14px", border: "1px solid #D1D5DB", borderRadius: 8, background: "white", fontSize: 13, fontWeight: 600, cursor: locating ? "wait" : "pointer" }}
        >
          {locating ? "Mencari lokasi..." : "Gunakan lokasi saya"}
        </button>
      </div>
      {error && (
        <p role="alert" style={{ color: "#B91C1C", fontSize: 13, margin: "6px 0 0" }}>
          {error}
        </p>
      )}
    </div>
  );
}
