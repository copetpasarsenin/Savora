"use client";

import { createContext, useContext, useState, useEffect, useRef, useCallback } from "react";
import {
  addItem as addItemPure,
  removeItem as removeItemPure,
  updateQty as updateQtyPure,
  clearCart as clearCartPure,
  computeSubtotal,
  computeCartServiceFee,
  loadCart,
  loadCartFor,
  saveCartFor,
  updateSavedCart,
  clearSavedCartFor,
  resolveNamespaceChange,
  cartStorageEventAction,
  priceSyncWrite,
} from "./cart";
import { getCurrentUserNamespace } from "./userStorage";
import { USER_CHANGED_EVENT } from "./auth";

const CartContext = createContext(null);

// localStorage = sumber kebenaran. Setiap perubahan lokal adalah read-modify-write SINKRON atas storage
// terbaru lalu state mengikuti; perubahan dari tab lain hanya diadopsi ke state, tidak pernah ditulis balik.
// (Dulu efek "simpan state tiap berubah" menggemakan state basi tab lain dan menimpa hasil merge login.)
export function CartProvider({ children }) {
  const [items, setItems] = useState([]);
  const [isHydrated, setIsHydrated] = useState(false);

  // Namespace (guest / user_<id>) yang dimiliki state `items` saat ini; null sebelum hydration.
  const nsRef = useRef(null);
  const itemsRef = useRef(items);
  useEffect(() => {
    itemsRef.current = items;
  }, [items]);

  // Hydration-safe: baca localStorage hanya setelah mount di client
  useEffect(() => {
    let active = true;
    queueMicrotask(() => {
      if (!active) return;
      nsRef.current = getCurrentUserNamespace();
      setItems(loadCart());
      setIsHydrated(true);
    });
    return () => {
      active = false;
    };
  }, []);

  // Akun berganti: merge=true (tab ini yang login) menggabung dari storage dan menulis sinkron di handler;
  // merge=false (tab lain) hanya memuat keranjang akun baru tanpa menulis.
  const syncCartNamespace = useCallback((merge) => {
    const prevNs = nsRef.current;
    const nextNs = getCurrentUserNamespace();
    if (prevNs === null || prevNs === nextNs) return;
    const { items: nextItems, write, clearNs } = resolveNamespaceChange(
      prevNs,
      nextNs,
      itemsRef.current,
      { guest: loadCartFor("guest"), [nextNs]: loadCartFor(nextNs) },
      { merge }
    );
    if (write) saveCartFor(write.ns, write.items);
    clearNs.forEach(clearSavedCartFor);
    nsRef.current = nextNs;
    setItems(nextItems);
  }, []);

  useEffect(() => {
    const onSameTab = () => syncCartNamespace(true);
    const onOtherTab = (e) => {
      const action = cartStorageEventAction(e.key, nsRef.current, getCurrentUserNamespace());
      if (action === "adopt") setItems(loadCartFor(nsRef.current));
      else if (action === "namespace") syncCartNamespace(false);
    };
    window.addEventListener(USER_CHANGED_EVENT, onSameTab);
    window.addEventListener("storage", onOtherTab);
    return () => {
      window.removeEventListener(USER_CHANGED_EVENT, onSameTab);
      window.removeEventListener("storage", onOtherTab);
    };
  }, [syncCartNamespace]);

  // Perubahan lokal: storage ditulis sebelum fungsi kembali (mis. item yang di-order hilang sebelum redirect).
  const mutate = (fn) => {
    // Akun berganti di tab lain tapi event-nya belum diproses: pindah namespace dulu, jangan tulis ke key lama.
    if (nsRef.current !== null && nsRef.current !== getCurrentUserNamespace()) syncCartNamespace(false);
    const ns = getCurrentUserNamespace();
    const next = updateSavedCart(ns, fn);
    nsRef.current = ns;
    setItems(next);
  };

  const addItem = (product, qty = 1) => mutate((current) => addItemPure(current, product, qty));
  const removeItem = (productId) => mutate((current) => removeItemPure(current, productId));
  const updateQty = (productId, qty) => mutate((current) => updateQtyPure(current, productId, qty));
  const clearCart = () => mutate(() => clearCartPure());

  // Harga snapshot bisa basi (harga dinamis F7). Panggil sebelum fetch; fungsi hasilnya menerapkan daftar
  // marketplace lengkap ke isi storage terbaru, atau membuangnya bila akun sudah berganti selama fetch.
  const beginPriceSync = () => {
    const startNs = getCurrentUserNamespace();
    return (products) => {
      const next = priceSyncWrite(startNs, getCurrentUserNamespace(), loadCartFor(startNs), products);
      if (!next) return;
      saveCartFor(startNs, next);
      if (nsRef.current === startNs) setItems(next);
    };
  };

  const count = items.reduce((sum, item) => sum + item.qty, 0);
  const subtotal = computeSubtotal(items);
  const serviceFee = computeCartServiceFee(items);
  const total = subtotal + serviceFee;

  return (
    <CartContext.Provider
      value={{
        items,
        count,
        addItem,
        removeItem,
        updateQty,
        clearCart,
        beginPriceSync,
        isHydrated,
        subtotal,
        serviceFee,
        total,
      }}
    >
      {children}
    </CartContext.Provider>
  );
}

export function useCart() {
  const context = useContext(CartContext);
  if (!context) {
    throw new Error("useCart harus dipakai di dalam CartProvider");
  }
  return context;
}
