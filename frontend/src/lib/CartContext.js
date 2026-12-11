"use client";

import { createContext, useContext, useState, useEffect, useRef, useCallback } from "react";
import {
  addItem as addItemPure,
  removeItem as removeItemPure,
  updateQty as updateQtyPure,
  clearCart as clearCartPure,
  computeSubtotal,
  computeCartServiceFee,
  syncCartPrices,
  loadCart,
  saveCart,
  removeSavedItem,
  loadCartFor,
  clearSavedCartFor,
  resolveNamespaceChange,
} from "./cart";
import { getCurrentUserNamespace } from "./userStorage";
import { USER_CHANGED_EVENT } from "./auth";

const CartContext = createContext(null);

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

  // Akun berganti (login/logout/ganti akun): ganti isi state sesuai resolveNamespaceChange, jangan pernah
  // menulis state milik namespace lama ke key baru. merge=false untuk perubahan dari tab lain.
  const syncCartNamespace = useCallback((merge = true) => {
    const prevNs = nsRef.current;
    const nextNs = getCurrentUserNamespace();
    if (prevNs === null || prevNs === nextNs) return;
    const { items: nextItems, clearNs } = resolveNamespaceChange(
      prevNs,
      nextNs,
      itemsRef.current,
      { guest: loadCartFor("guest"), [nextNs]: loadCartFor(nextNs) },
      { merge }
    );
    nsRef.current = nextNs;
    clearNs.forEach(clearSavedCartFor);
    setItems(nextItems);
  }, []);

  useEffect(() => {
    const onSameTab = () => syncCartNamespace(true);
    const onOtherTab = (e) => {
      if (e.key === null || e.key === "saveplate_user") syncCartNamespace(false);
    };
    window.addEventListener(USER_CHANGED_EVENT, onSameTab);
    window.addEventListener("storage", onOtherTab);
    return () => {
      window.removeEventListener(USER_CHANGED_EVENT, onSameTab);
      window.removeEventListener("storage", onOtherTab);
    };
  }, [syncCartNamespace]);

  // Persist ke localStorage setiap kali items berubah (kecuali saat hydration pertama).
  // Pengaman: bila namespace sudah berganti tanpa terdeteksi, sinkronkan dulu, jangan simpan state lama.
  useEffect(() => {
    if (!isHydrated) return;
    if (getCurrentUserNamespace() !== nsRef.current) {
      syncCartNamespace();
      return;
    }
    saveCart(items);
  }, [items, isHydrated, syncCartNamespace]);

  const addItem = (product, qty = 1) => {
    setItems((current) => addItemPure(current, product, qty));
  };

  const removeItem = (productId) => {
    removeSavedItem(productId);
    setItems((current) => removeItemPure(current, productId));
  };

  const updateQty = (productId, qty) => {
    setItems((current) => updateQtyPure(current, productId, qty));
  };

  // Harga snapshot bisa basi (harga dinamis F7): perbarui dari daftar marketplace lengkap.
  const syncPrices = (products) => {
    setItems((current) => syncCartPrices(current, products));
  };

  const clearCart = () => {
    setItems(clearCartPure());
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
        syncPrices,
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
