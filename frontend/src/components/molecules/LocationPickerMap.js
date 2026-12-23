"use client";

import { useEffect } from "react";
import { MapContainer, TileLayer, Marker, useMap, useMapEvents } from "react-leaflet";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import iconUrl from "leaflet/dist/images/marker-icon.png";
import iconRetinaUrl from "leaflet/dist/images/marker-icon-2x.png";
import shadowUrl from "leaflet/dist/images/marker-shadow.png";
import { DEFAULT_MAP_CENTER } from "@/lib/constants";

// Ikon default Leaflet mencari gambar lewat path CSS yang rusak di bundler; pasang URL eksplisit.
const pinIcon = L.icon({
  iconUrl: iconUrl.src ?? iconUrl,
  iconRetinaUrl: iconRetinaUrl.src ?? iconRetinaUrl,
  shadowUrl: shadowUrl.src ?? shadowUrl,
  iconSize: [25, 41],
  iconAnchor: [12, 41],
  shadowSize: [41, 41],
});

function ClickHandler({ onPick }) {
  useMapEvents({ click: (e) => onPick(e.latlng.lat, e.latlng.lng) });
  return null;
}

// Geser peta ke pin hanya saat focusKey berubah (mis. setelah "Gunakan lokasi saya").
function Recenter({ value, focusKey }) {
  const map = useMap();
  useEffect(() => {
    if (focusKey && value) map.setView([value.lat, value.lon], Math.max(map.getZoom(), 15));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [focusKey]);
  return null;
}

export default function LocationPickerMap({ value, onPick, focusKey, height = 280 }) {
  const center = value || DEFAULT_MAP_CENTER;
  return (
    <MapContainer
      center={[center.lat, center.lon]}
      zoom={value ? 15 : 12}
      style={{ height, width: "100%", borderRadius: 8 }}
    >
      <TileLayer
        attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
        url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
      />
      <ClickHandler onPick={onPick} />
      <Recenter value={value} focusKey={focusKey} />
      {value && (
        <Marker
          position={[value.lat, value.lon]}
          icon={pinIcon}
          draggable
          eventHandlers={{
            dragend: (e) => {
              const p = e.target.getLatLng();
              // Ditolak (di luar bbox): kembalikan pin ke posisi tersimpan.
              if (!onPick(p.lat, p.lng)) e.target.setLatLng([value.lat, value.lon]);
            },
          }}
        />
      )}
    </MapContainer>
  );
}
