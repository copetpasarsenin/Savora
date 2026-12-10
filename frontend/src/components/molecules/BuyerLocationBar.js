"use client";

import { useEffect, useRef, useState } from "react";
import { MapPin, LocateFixed } from "lucide-react";
import { SUPPORTED_CITIES, isInIndonesia } from "@/lib/constants";
import { getToken } from "@/lib/auth";
import { baseUrl } from "@/lib/apiBase";

const CITY_KEY = "saveplate_city";
const COORDS_KEY = "saveplate_coords"; // sessionStorage saja: koordinat tidak disimpan permanen

// Kota awal: profil (kalau login), selain itu pilihan terakhir di browser ini.
async function loadInitialCity() {
  const token = getToken();
  if (token) {
    try {
      // fetch polos, bukan apiGet: token kedaluwarsa tidak boleh melempar pengunjung ke /login
      const res = await fetch(`${baseUrl()}/api/me`, {
        headers: { Authorization: `Bearer ${token}` },
        signal: AbortSignal.timeout(10000),
      });
      const city = res.ok ? (await res.json())?.data?.customer_profile?.city : "";
      if (SUPPORTED_CITIES.includes(city)) return city;
    } catch {
      // backend mati: pakai pilihan tersimpan
    }
  }
  const saved = localStorage.getItem(CITY_KEY);
  return SUPPORTED_CITIES.includes(saved) ? saved : "";
}

function loadSessionCoords() {
  try {
    const c = JSON.parse(sessionStorage.getItem(COORDS_KEY));
    return c && isInIndonesia(c.lat, c.lon) ? c : null;
  } catch {
    return null;
  }
}

export function useBuyerLocation() {
  const [city, setCityState] = useState("");
  const [coords, setCoords] = useState(null);
  const [locating, setLocating] = useState(false);
  const [geoError, setGeoError] = useState("");
  const picked = useRef(false);

  useEffect(() => {
    let active = true;
    queueMicrotask(() => {
      if (active) setCoords(loadSessionCoords());
    });
    loadInitialCity().then((initial) => {
      if (active && !picked.current) setCityState(initial);
    });
    return () => {
      active = false;
    };
  }, []);

  const setCity = (next) => {
    picked.current = true;
    setCityState(next);
    localStorage.setItem(CITY_KEY, next);
  };

  // Hanya dipanggil dari klik: browser tidak meminta izin saat halaman dibuka.
  const locate = () => {
    setGeoError("");
    if (!navigator.geolocation) {
      setGeoError("Browser ini tidak mendukung lokasi. Pilih kota saja.");
      return;
    }
    setLocating(true);
    navigator.geolocation.getCurrentPosition(
      ({ coords: c }) => {
        setLocating(false);
        // Backend menolak koordinat di luar Indonesia (400).
        if (!isInIndonesia(c.latitude, c.longitude)) {
          setGeoError("Lokasimu di luar jangkauan layanan. Pilih kota saja.");
          return;
        }
        const next = { lat: c.latitude, lon: c.longitude };
        setCoords(next);
        sessionStorage.setItem(COORDS_KEY, JSON.stringify(next));
      },
      (err) => {
        setLocating(false);
        setGeoError(
          err.code === 1
            ? "Izin lokasi ditolak. Rekomendasi tetap memakai kota pilihanmu."
            : "Lokasi tidak bisa dibaca. Coba lagi atau pilih kota saja.",
        );
      },
      { timeout: 10000, maximumAge: 60000 },
    );
  };

  const clearCoords = () => {
    setCoords(null);
    sessionStorage.removeItem(COORDS_KEY);
  };

  return { city, setCity, coords, locate, clearCoords, locating, geoError };
}

export default function BuyerLocationBar({ location }) {
  const { city, setCity, coords, locate, clearCoords, locating, geoError } = location;
  return (
    <div className="buyer-location">
      <MapPin size={16} color="#006a3f" />
      <select aria-label="Kota" value={city} onChange={(e) => setCity(e.target.value)}>
        <option value="">Pilih kota</option>
        {SUPPORTED_CITIES.map((c) => (
          <option key={c} value={c}>{c}</option>
        ))}
      </select>
      <button type="button" onClick={coords ? clearCoords : locate} disabled={locating} className={coords ? "is-active" : ""}>
        <LocateFixed size={14} />
        {locating ? "Mencari lokasi..." : coords ? "Lokasi aktif · Matikan" : "Gunakan lokasi saya"}
      </button>
      {geoError && <span role="alert">{geoError}</span>}
    </div>
  );
}
