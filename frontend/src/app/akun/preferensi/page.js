"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { useAuthGuard } from "@/lib/useAuthGuard";
import SavePlateNavbar from "@/components/navbar/SavePlateNavbar";
import {
  FOOD_INTEREST_CLUSTERS,
  FOOD_INTEREST_TAGS,
  fetchFoodPreferences,
  saveFoodPreferences,
  toggleInterest,
} from "@/lib/preferences";

const ALLOWED_ROLES = ["CUSTOMER"];

function InterestGroup({ legend, hint, options, selected, onToggle, disabled }) {
  return (
    <fieldset style={{ border: "none", padding: 0, margin: "0 0 28px" }}>
      <legend className="beranda-akun-section-title" style={{ marginBottom: 4 }}>{legend}</legend>
      <p style={{ color: "#6B7280", fontSize: 14, margin: "0 0 12px" }}>{hint}</p>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 10 }}>
        {options.map((o) => {
          const on = selected.includes(o.value);
          return (
            <button
              key={o.value}
              type="button"
              aria-pressed={on}
              disabled={disabled}
              onClick={() => onToggle(o.value)}
              style={{
                padding: "10px 16px",
                borderRadius: 999,
                border: `1.5px solid ${on ? "#16a34a" : "#D1D5DB"}`,
                background: on ? "#DCFCE7" : "#ffffff",
                color: on ? "#166534" : "#374151",
                fontWeight: on ? 600 : 500,
                fontSize: 14,
                cursor: disabled ? "default" : "pointer",
              }}
            >
              {o.label}
            </button>
          );
        })}
      </div>
    </fieldset>
  );
}

export default function PreferensiPage() {
  const router = useRouter();
  const { loading: authLoading } = useAuthGuard(ALLOWED_ROLES);
  const [onboarding, setOnboarding] = useState(false);
  const [selected, setSelected] = useState([]);
  const [status, setStatus] = useState("loading"); // loading | ready | saving
  const [error, setError] = useState("");

  useEffect(() => {
    if (authLoading) return;
    let active = true;
    // CSR-safe tanpa Suspense, sama dengan pola ?registered=1 di halaman login.
    const fromLogin = new URLSearchParams(window.location.search).get("onboarding") === "1";
    queueMicrotask(() => { if (active) setOnboarding(fromLogin); });
    fetchFoodPreferences()
      .then((d) => { if (active) setSelected(d?.food_interests || []); })
      .catch((e) => { if (active) setError(e.message || "Gagal memuat minat"); })
      .finally(() => { if (active) setStatus("ready"); });
    return () => { active = false; };
  }, [authLoading]);

  const done = () => router.push(onboarding ? "/" : "/akun");

  const save = async (interests) => {
    setStatus("saving");
    setError("");
    try {
      await saveFoodPreferences(interests);
      done();
    } catch (e) {
      setError(e.message || "Gagal menyimpan minat");
      setStatus("ready");
    }
  };

  // Lewati tidak boleh menghalangi pembeli: gagal simpan pun tetap lanjut (ditanya lagi saat login berikutnya).
  const skip = async () => {
    setStatus("saving");
    try {
      await saveFoodPreferences([]);
    } catch {
      // diabaikan
    }
    done();
  };

  if (authLoading) {
    return <div style={{ padding: "40px", color: "#6B7280" }}>Memuat...</div>;
  }

  const busy = status !== "ready";
  const toggle = (v) => setSelected((s) => toggleInterest(s, v));

  return (
    <div style={{ background: "#ffffff", fontFamily: '"Plus Jakarta Sans", sans-serif', minHeight: "100vh" }}>
      <SavePlateNavbar />

      <main className="beranda-akun-main">
        <h1 className="beranda-akun-title">{onboarding ? "Kamu suka makanan apa?" : "Minat Makanan"}</h1>
        <p className="beranda-akun-subtitle">
          Pilihanmu dipakai untuk mengurutkan rekomendasi selama kamu belum punya riwayat pesanan.
          Setelah kamu membeli, riwayat pesanan makin berperan. Bisa diubah kapan saja dari halaman Akun.
        </p>

        {status === "loading" ? (
          <div className="beranda-akun-loading">Memuat minat…</div>
        ) : (
          <>
            <InterestGroup
              legend="Jenis makanan"
              hint="Pilih satu atau lebih."
              options={FOOD_INTEREST_CLUSTERS}
              selected={selected}
              onToggle={toggle}
              disabled={busy}
            />
            <InterestGroup
              legend="Ciri makanan"
              hint="Opsional."
              options={FOOD_INTEREST_TAGS}
              selected={selected}
              onToggle={toggle}
              disabled={busy}
            />
          </>
        )}

        {error && (
          <p role="alert" style={{ color: "#B91C1C", fontSize: 14, margin: "0 0 16px" }}>{error}</p>
        )}

        <div style={{ display: "flex", flexWrap: "wrap", gap: 12, alignItems: "center" }}>
          <button
            type="button"
            onClick={() => save(selected)}
            disabled={busy}
            style={{
              padding: "12px 24px", borderRadius: 10, border: "none", background: busy ? "#86EFAC" : "#16a34a",
              color: "#ffffff", fontWeight: 600, fontSize: 15, cursor: busy ? "default" : "pointer",
            }}
          >
            {status === "saving" ? "Menyimpan…" : "Simpan"}
          </button>
          {onboarding ? (
            <button
              type="button"
              onClick={skip}
              disabled={busy}
              style={{ padding: "12px 16px", border: "none", background: "none", color: "#4B5563", fontSize: 15, cursor: busy ? "default" : "pointer", textDecoration: "underline" }}
            >
              Lewati
            </button>
          ) : (
            <Link href="/akun" style={{ color: "#4B5563", fontSize: 15 }}>Batal</Link>
          )}
        </div>
      </main>
    </div>
  );
}
