"use client";

import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { ShoppingCart } from "lucide-react";
import { useCart } from "@/lib/CartContext";
import { canAddToCart } from "@/lib/cart";

// Ikon keranjang di kartu produk: tambah 1 porsi (addItem sama dengan halaman detail), tanpa pindah halaman.
export default function CardCartButton({ product, ended }) {
  const { items, addItem } = useCart();
  const [added, setAdded] = useState(false);
  const enabled = canAddToCart(product, items, ended);

  useEffect(() => {
    if (!added) return;
    const t = setTimeout(() => setAdded(false), 2000);
    return () => clearTimeout(t);
  }, [added]);

  return (
    <>
      <button
        type="button"
        className="beranda-product-cart"
        disabled={!enabled}
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          if (!enabled) return;
          addItem(product, 1);
          setAdded(true);
        }}
        aria-label={`Tambah ke keranjang ${product.name}`}
      >
        <ShoppingCart size={17} />
      </button>
      {added && createPortal(
        // Portal: kartu ber-transform saat hover + overflow hidden akan memotong elemen fixed.
        <div
          role="status"
          style={{ position: "fixed", left: "50%", bottom: "24px", transform: "translateX(-50%)", zIndex: 1000, background: "#1d1d1d", color: "#fff", padding: "10px 18px", borderRadius: "12px", fontSize: "13px", fontWeight: 600, boxShadow: "0 4px 12px rgba(0,0,0,0.2)" }}
        >
          Ditambahkan ke keranjang
        </div>,
        document.body
      )}
    </>
  );
}
