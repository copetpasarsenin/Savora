import test from "node:test";
import assert from "node:assert/strict";
import {
  addItem,
  removeItem,
  updateQty,
  computeSubtotal,
  computeServiceFee,
  computeTotal,
  clearCart,
  loadCart,
  saveCart,
  mergeCarts,
  resolveNamespaceChange,
  canAddToCart,
} from "../src/lib/cart.js";

// Mock localStorage untuk test
const createMockLocalStorage = () => {
  let store = {};
  return {
    getItem: (key) => store[key] || null,
    setItem: (key, value) => {
      store[key] = value.toString();
    },
    clear: () => {
      store = {};
    },
  };
};

// ---------------------------------------------------------------------------
// addItem
// ---------------------------------------------------------------------------

test("addItem menambah item baru ke keranjang kosong", () => {
  const items = [];
  const product = {
    id: 1,
    name: "Nasi Goreng",
    photo_url: "foto.jpg",
    rescue_price: 15000,
    stock: 10,
  };

  const result = addItem(items, product, 2);

  assert.equal(result.length, 1);
  assert.equal(result[0].id, 1);
  assert.equal(result[0].qty, 2);
  assert.equal(result[0].rescue_price, 15000);
});

test("addItem menambahkan qty ke item yang sudah ada", () => {
  const items = [
    {
      id: 1,
      name: "Nasi Goreng",
      photo_url: "foto.jpg",
      rescue_price: 15000,
      stock: 10,
      qty: 2,
    },
  ];
  const product = {
    id: 1,
    name: "Nasi Goreng",
    photo_url: "foto.jpg",
    rescue_price: 15000,
    stock: 10,
  };

  const result = addItem(items, product, 3);

  assert.equal(result.length, 1);
  assert.equal(result[0].qty, 5);
});

test("addItem clamp qty ke stock saat menambah item baru", () => {
  const items = [];
  const product = {
    id: 1,
    name: "Nasi Goreng",
    photo_url: "foto.jpg",
    rescue_price: 15000,
    stock: 5,
  };

  const result = addItem(items, product, 10);

  assert.equal(result[0].qty, 5);
});

test("addItem clamp total qty ke stock saat menambah ke item existing", () => {
  const items = [
    {
      id: 1,
      name: "Nasi Goreng",
      photo_url: "foto.jpg",
      rescue_price: 15000,
      stock: 10,
      qty: 8,
    },
  ];
  const product = {
    id: 1,
    name: "Nasi Goreng",
    photo_url: "foto.jpg",
    rescue_price: 15000,
    stock: 10,
  };

  const result = addItem(items, product, 5);

  assert.equal(result[0].qty, 10);
});

test("addItem menambah item berbeda ke keranjang", () => {
  const items = [
    {
      id: 1,
      name: "Nasi Goreng",
      photo_url: "foto1.jpg",
      rescue_price: 15000,
      stock: 10,
      qty: 2,
    },
  ];
  const product = {
    id: 2,
    name: "Mie Ayam",
    photo_url: "foto2.jpg",
    rescue_price: 12000,
    stock: 8,
  };

  const result = addItem(items, product, 1);

  assert.equal(result.length, 2);
  assert.equal(result[1].id, 2);
  assert.equal(result[1].qty, 1);
});

test("addItem return items unchanged jika product null atau tanpa id", () => {
  const items = [{ id: 1, qty: 2 }];

  assert.deepEqual(addItem(items, null, 1), items);
  assert.deepEqual(addItem(items, {}, 1), items);
  assert.deepEqual(addItem(items, { name: "Test" }, 1), items);
});

// ---------------------------------------------------------------------------
// removeItem
// ---------------------------------------------------------------------------

test("removeItem menghapus item dari keranjang", () => {
  const items = [
    { id: 1, name: "Item 1", qty: 2 },
    { id: 2, name: "Item 2", qty: 1 },
  ];

  const result = removeItem(items, 1);

  assert.equal(result.length, 1);
  assert.equal(result[0].id, 2);
});

test("removeItem tidak mengubah keranjang jika id tidak ditemukan", () => {
  const items = [
    { id: 1, name: "Item 1", qty: 2 },
    { id: 2, name: "Item 2", qty: 1 },
  ];

  const result = removeItem(items, 999);

  assert.equal(result.length, 2);
});

test("removeItem bisa menghapus item terakhir", () => {
  const items = [{ id: 1, name: "Item 1", qty: 2 }];

  const result = removeItem(items, 1);

  assert.equal(result.length, 0);
});

// ---------------------------------------------------------------------------
// updateQty
// ---------------------------------------------------------------------------

test("updateQty mengupdate quantity item", () => {
  const items = [
    { id: 1, name: "Item 1", stock: 10, qty: 2 },
    { id: 2, name: "Item 2", stock: 5, qty: 1 },
  ];

  const result = updateQty(items, 1, 5);

  assert.equal(result[0].qty, 5);
  assert.equal(result[1].qty, 1);
});

test("updateQty clamp qty ke minimal 1", () => {
  const items = [{ id: 1, name: "Item 1", stock: 10, qty: 5 }];

  const result = updateQty(items, 1, 0);
  assert.equal(result[0].qty, 1);

  const result2 = updateQty(items, 1, -5);
  assert.equal(result2[0].qty, 1);
});

test("updateQty clamp qty ke maksimal stock", () => {
  const items = [{ id: 1, name: "Item 1", stock: 10, qty: 5 }];

  const result = updateQty(items, 1, 15);

  assert.equal(result[0].qty, 10);
});

test("updateQty tidak mengubah item lain", () => {
  const items = [
    { id: 1, name: "Item 1", stock: 10, qty: 2 },
    { id: 2, name: "Item 2", stock: 5, qty: 3 },
  ];

  const result = updateQty(items, 1, 7);

  assert.equal(result[0].qty, 7);
  assert.equal(result[1].qty, 3);
});

test("updateQty tidak mengubah keranjang jika id tidak ditemukan", () => {
  const items = [{ id: 1, name: "Item 1", stock: 10, qty: 2 }];

  const result = updateQty(items, 999, 5);

  assert.equal(result[0].qty, 2);
});

// ---------------------------------------------------------------------------
// computeSubtotal
// ---------------------------------------------------------------------------

test("computeSubtotal menghitung total rescue_price × qty", () => {
  const items = [
    { id: 1, rescue_price: 15000, qty: 2 },
    { id: 2, rescue_price: 12000, qty: 3 },
  ];

  const result = computeSubtotal(items);

  assert.equal(result, 15000 * 2 + 12000 * 3);
});

test("computeSubtotal return 0 untuk keranjang kosong", () => {
  const result = computeSubtotal([]);

  assert.equal(result, 0);
});

test("computeSubtotal hitung satu item", () => {
  const items = [{ id: 1, rescue_price: 20000, qty: 1 }];

  const result = computeSubtotal(items);

  assert.equal(result, 20000);
});

// ---------------------------------------------------------------------------
// computeServiceFee
// ---------------------------------------------------------------------------

test("computeServiceFee menghitung 5% dari subtotal", () => {
  const result = computeServiceFee(100000);

  assert.equal(result, 5000);
});

test("computeServiceFee membulatkan hasil", () => {
  const result = computeServiceFee(10001);

  assert.equal(result, Math.round(10001 * 0.05));
});

test("computeServiceFee return 0 untuk subtotal 0", () => {
  const result = computeServiceFee(0);

  assert.equal(result, 0);
});

// ---------------------------------------------------------------------------
// computeTotal
// ---------------------------------------------------------------------------

test("computeTotal menghitung subtotal + service fee 5%", () => {
  const items = [
    { id: 1, rescue_price: 15000, qty: 2 },
    { id: 2, rescue_price: 10000, qty: 1 },
  ];

  const result = computeTotal(items);
  const expectedSubtotal = 15000 * 2 + 10000 * 1;
  const expectedServiceFee = Math.round(expectedSubtotal * 0.05);
  const expectedTotal = expectedSubtotal + expectedServiceFee;

  assert.equal(result, expectedTotal);
});

test("computeTotal return 0 untuk keranjang kosong", () => {
  const result = computeTotal([]);

  assert.equal(result, 0);
});

// ---------------------------------------------------------------------------
// clearCart
// ---------------------------------------------------------------------------

test("clearCart return array kosong", () => {
  const result = clearCart();

  assert.deepEqual(result, []);
});

// ---------------------------------------------------------------------------
// loadCart & saveCart (dengan mock localStorage)
// ---------------------------------------------------------------------------

test("saveCart menyimpan items ke localStorage", () => {
  const mockStorage = createMockLocalStorage();
  global.window = { localStorage: mockStorage };

  const items = [{ id: 1, name: "Test", qty: 2 }];
  saveCart(items);

  // Kunci menggunakan namespace "guest" karena tidak ada user login
  const stored = mockStorage.getItem("saveplate_cart_guest");
  assert.equal(stored, JSON.stringify(items));

  delete global.window;
});

test("loadCart membaca items dari localStorage", () => {
  const mockStorage = createMockLocalStorage();
  const items = [{ id: 1, name: "Test", qty: 2 }];
  // Kunci menggunakan namespace "guest" karena tidak ada user login
  mockStorage.setItem("saveplate_cart_guest", JSON.stringify(items));

  global.window = { localStorage: mockStorage };

  const result = loadCart();

  assert.deepEqual(result, items);

  delete global.window;
});

test("loadCart return array kosong jika localStorage kosong", () => {
  const mockStorage = createMockLocalStorage();
  global.window = { localStorage: mockStorage };

  const result = loadCart();

  assert.deepEqual(result, []);

  delete global.window;
});

test("loadCart return array kosong jika JSON rusak", () => {
  const mockStorage = createMockLocalStorage();
  mockStorage.setItem("saveplate_cart", "{invalid json");

  global.window = { localStorage: mockStorage };

  const result = loadCart();

  assert.deepEqual(result, []);

  delete global.window;
});

test("loadCart return array kosong jika data bukan array", () => {
  const mockStorage = createMockLocalStorage();
  mockStorage.setItem("saveplate_cart", JSON.stringify({ not: "array" }));

  global.window = { localStorage: mockStorage };

  const result = loadCart();

  assert.deepEqual(result, []);

  delete global.window;
});

test("loadCart return array kosong di environment SSR (window undefined)", () => {
  const result = loadCart();

  assert.deepEqual(result, []);
});

test("saveCart tidak crash di environment SSR (window undefined)", () => {
  const items = [{ id: 1, qty: 2 }];

  assert.doesNotThrow(() => saveCart(items));
});

// ---------------------------------------------------------------------------
// Harga dinamis F7: snapshot tidak dipercaya
// ---------------------------------------------------------------------------
import { syncCartPrices, computeCartServiceFee } from "../src/lib/cart.js";

test("addItem menyimpan unit_price dari pricing.unit_price", () => {
  const result = addItem([], { id: "1", name: "A", rescue_price: 20000, pricing: { unit_price: 17000 }, stock: 5 }, 1);
  assert.equal(result[0].unit_price, 17000);
  assert.equal(result[0].rescue_price, 20000);
});

test("computeSubtotal memakai unit_price, item lama tanpa unit_price jatuh ke rescue_price", () => {
  const items = [
    { id: 1, rescue_price: 20000, unit_price: 17000, qty: 2 },
    { id: 2, rescue_price: 10000, qty: 1 },
  ];
  assert.equal(computeSubtotal(items), 44000);
});

test("computeCartServiceFee membulatkan per item seperti backend (1 order per produk)", () => {
  // 10010 * 5% = 500.5 -> 501 per item; gabungan 20020 * 5% = 1001 (beda 1 rupiah)
  const items = [
    { id: 1, unit_price: 10010, qty: 1 },
    { id: 2, unit_price: 10010, qty: 1 },
  ];
  assert.equal(computeCartServiceFee(items), 1002);
  assert.equal(computeTotal(items), 20020 + 1002);
});

test("syncCartPrices memakai harga terbaru dan mencatat harga lama bila berbeda", () => {
  const items = [
    { id: "1", rescue_price: 20000, unit_price: 20000, stock: 5, qty: 2 },
    { id: "2", rescue_price: 10000, unit_price: 10000, stock: 5, qty: 1 },
  ];
  const products = [
    { id: "1", rescue_price: 20000, pricing: { unit_price: 15000 }, stock: 5 },
    { id: "2", rescue_price: 10000, pricing: { unit_price: 10000 }, stock: 5 },
  ];
  const result = syncCartPrices(items, products);
  assert.equal(result[0].unit_price, 15000);
  assert.equal(result[0].prev_unit_price, 20000);
  assert.equal(result[1].unit_price, 10000);
  assert.equal(result[1].prev_unit_price, undefined);
  assert.equal(computeSubtotal(result), 40000);
});

test("syncCartPrices menandai produk yang hilang dari marketplace atau stok habis sebagai unavailable", () => {
  const items = [
    { id: "1", rescue_price: 20000, stock: 5, qty: 2 },
    { id: "2", rescue_price: 10000, stock: 5, qty: 3 },
    { id: "3", rescue_price: 10000, stock: 5, qty: 4 },
  ];
  const products = [
    { id: "2", rescue_price: 10000, stock: 0 },
    { id: "3", rescue_price: 10000, stock: 2 },
  ];
  const result = syncCartPrices(items, products);
  assert.equal(result[0].unavailable, true);
  assert.equal(result[1].unavailable, true);
  assert.equal(result[2].unavailable, false);
  assert.equal(result[2].qty, 2, "qty di-clamp ke stok terbaru");
  assert.equal(computeSubtotal(result), 20000, "item unavailable tidak ikut subtotal");
  assert.equal(computeCartServiceFee(result), 1000);
});

// ---------------------------------------------------------------------------
// Checkout per item: item berikutnya + hapus yang langsung tersimpan
// ---------------------------------------------------------------------------
import { nextCheckoutItem, updateSavedCart, loadCartFor, saveCartFor, cartStorageEventAction, priceSyncWrite } from "../src/lib/cart.js";
import { getCurrentUserNamespace } from "../src/lib/userStorage.js";

test("nextCheckoutItem memilih item tersedia pertama, null bila tidak ada", () => {
  assert.equal(nextCheckoutItem([]), null);
  assert.equal(nextCheckoutItem([{ id: 1, unavailable: true }]), null);
  assert.equal(nextCheckoutItem([{ id: 1, unavailable: true }, { id: 2 }, { id: 3 }]).id, 2);
});

test("nextCheckoutItem berpindah ke item 2 setelah item 1 dihapus, lalu null", () => {
  let items = [{ id: 1 }, { id: 2 }];
  items = removeItem(items, nextCheckoutItem(items).id);
  assert.equal(nextCheckoutItem(items).id, 2);
  items = removeItem(items, 2);
  assert.equal(nextCheckoutItem(items), null);
});

for (const [label, user, key, otherKey] of [
  ["guest", null, "saveplate_cart_guest", "saveplate_cart_user_7"],
  ["user login", { id: 7 }, "saveplate_cart_user_7", "saveplate_cart_guest"],
]) {
  test(`hapus item yang di-order langsung menulis localStorage (${label}) sebelum render/redirect, tanpa menyentuh keranjang lain`, () => {
    const storage = createMockLocalStorage();
    if (user) storage.setItem("saveplate_user", JSON.stringify(user));
    storage.setItem(key, JSON.stringify([{ id: "1", qty: 2 }, { id: "2", qty: 1 }]));
    const other = JSON.stringify([{ id: "1", qty: 9 }]);
    storage.setItem(otherKey, other);
    global.window = { localStorage: storage };

    // Jalur yang sama dengan CartContext.removeItem: RMW sinkron atas namespace akun aktif.
    const next = updateSavedCart(getCurrentUserNamespace(), (items) => removeItem(items, "1"));

    // Storage sudah berubah saat fungsi kembali (belum ada render/redirect apa pun).
    assert.deepEqual(next, [{ id: "2", qty: 1 }]);
    assert.deepEqual(JSON.parse(storage.getItem(key)), [{ id: "2", qty: 1 }]);
    assert.equal(storage.getItem(otherKey), other);
    assert.equal(storage.getItem("saveplate_cart"), null);

    delete global.window;
  });
}

// ---------------------------------------------------------------------------
// mergeCarts
// ---------------------------------------------------------------------------

const it = (id, qty, stock = 10, extra = {}) => ({ id, name: `P${id}`, qty, stock, ...extra });

test("mergeCarts: item beda ditambahkan (akun dulu, lalu item guest)", () => {
  const out = mergeCarts([it(2, 1)], [it(1, 3)]);
  assert.deepEqual(out.map((i) => [i.id, i.qty]), [[1, 3], [2, 1]]);
});

test("mergeCarts: item sama -> qty dijumlah", () => {
  const out = mergeCarts([it(1, 2)], [it(1, 3)]);
  assert.equal(out.length, 1);
  assert.equal(out[0].qty, 5);
});

test("mergeCarts: item sama -> stock terkecil, qty dibatasi stock itu", () => {
  const out = mergeCarts([it(1, 4, 5)], [it(1, 4, 8)]);
  assert.equal(out[0].stock, 5);
  assert.equal(out[0].qty, 5);
});

test("mergeCarts: stock tidak diketahui satu sisi -> pakai yang diketahui; keduanya tidak ada -> tanpa batas", () => {
  assert.equal(mergeCarts([it(1, 4, undefined)], [it(1, 4, 6)])[0].qty, 6);
  assert.equal(mergeCarts([it(1, 4, undefined)], [it(1, 4, undefined)])[0].qty, 8);
});

test("mergeCarts: id angka vs string dianggap sama", () => {
  assert.equal(mergeCarts([it("1", 1)], [it(1, 1)]).length, 1);
});

test("mergeCarts: sisi kosong / null mengembalikan sisi lain; input tidak dimutasi", () => {
  const g = [it(1, 1)];
  const a = [it(2, 2)];
  const gCopy = JSON.stringify(g);
  const aCopy = JSON.stringify(a);
  assert.deepEqual(mergeCarts([], a), a);
  assert.deepEqual(mergeCarts(g, []), g);
  assert.deepEqual(mergeCarts(null, undefined), []);
  mergeCarts(g, a);
  assert.equal(JSON.stringify(g), gCopy);
  assert.equal(JSON.stringify(a), aCopy);
});

// ---------------------------------------------------------------------------
// resolveNamespaceChange
// ---------------------------------------------------------------------------

test("resolveNamespaceChange: namespace sama -> state dipertahankan, tidak ada yang ditulis/dibersihkan", () => {
  const state = [it(1, 1)];
  const r = resolveNamespaceChange("guest", "guest", state, { guest: [it(9, 9)] });
  assert.equal(r.items, state);
  assert.equal(r.write, null);
  assert.deepEqual(r.clearNs, []);
});

test("resolveNamespaceChange: guest -> akun digabung dari storage guest, hasil ditulis ke akun, key guest dibersihkan", () => {
  // State guest basi ([]) diabaikan: sumber merge adalah isi storage guest terbaru.
  const r = resolveNamespaceChange("guest", "user_1", [], { guest: [it(2, 1)], user_1: [it(1, 1)] });
  assert.deepEqual(r.items.map((i) => i.id), [1, 2]);
  assert.deepEqual(r.write, { ns: "user_1", items: r.items });
  assert.deepEqual(r.clearNs, ["guest"]);
});

test("resolveNamespaceChange: guest -> akun dari tab lain (merge:false) memuat akun saja, tanpa menulis", () => {
  const r = resolveNamespaceChange("guest", "user_1", [it(2, 1)], { guest: [it(2, 1)], user_1: [it(1, 1)] }, { merge: false });
  assert.deepEqual(r.items.map((i) => i.id), [1]);
  assert.equal(r.write, null);
  assert.deepEqual(r.clearNs, []);
});

test("resolveNamespaceChange: akun -> guest memuat guest, state akun tidak bocor, tidak ada yang dibersihkan", () => {
  const r = resolveNamespaceChange("user_1", "guest", [it(1, 1)], { guest: [] });
  assert.deepEqual(r.items, []);
  assert.equal(r.write, null);
  assert.deepEqual(r.clearNs, []);
});

test("resolveNamespaceChange: akun -> akun lain memuat akun baru tanpa membawa state lama", () => {
  const r = resolveNamespaceChange("user_1", "user_2", [it(1, 1)], { user_2: [it(5, 2)] });
  assert.deepEqual(r.items.map((i) => i.id), [5]);
  assert.deepEqual(r.clearNs, []);
});

test("resolveNamespaceChange: simpanan akun baru kosong/tak ada -> []", () => {
  assert.deepEqual(resolveNamespaceChange("user_1", "user_2", [it(1, 1)], {}).items, []);
});

test("canAddToCart: boleh bila stok ada, timer belum habis, keranjang di bawah stok", () => {
  const p = { id: 7, stock: 2 };
  assert.equal(canAddToCart(p, [], false), true);
  assert.equal(canAddToCart(p, [{ id: 7, qty: 1 }], false), true);
});

test("canAddToCart: tidak boleh bila ended, stok habis/tak diketahui, atau qty keranjang = stok", () => {
  const p = { id: 7, stock: 2 };
  assert.equal(canAddToCart(p, [], true), false);
  assert.equal(canAddToCart({ id: 7, stock: 0 }, [], false), false);
  assert.equal(canAddToCart({ id: 7 }, [], false), false);
  assert.equal(canAddToCart(p, [{ id: 7, qty: 2 }], false), false);
  assert.equal(canAddToCart(null, [], false), false);
});

// ---------------------------------------------------------------------------
// Sinkron lintas tab: storage = sumber kebenaran, tab lain hanya membaca
// ---------------------------------------------------------------------------

test("cartStorageEventAction: key keranjang namespace aktif -> adopt; key namespace lain/key asing -> ignore", () => {
  assert.equal(cartStorageEventAction("saveplate_cart_user_1", "user_1", "user_1"), "adopt");
  assert.equal(cartStorageEventAction("saveplate_cart_guest", "user_1", "user_1"), "ignore");
  assert.equal(cartStorageEventAction("saveplate_city", "user_1", "user_1"), "ignore");
  assert.equal(cartStorageEventAction("saveplate_cart_user_1", null, "user_1"), "ignore", "belum hydration");
});

test("cartStorageEventAction: saveplate_user / clear() -> namespace bila akun berganti, adopt bila tetap", () => {
  assert.equal(cartStorageEventAction("saveplate_user", "guest", "user_1"), "namespace");
  assert.equal(cartStorageEventAction("saveplate_user", "user_1", "guest"), "namespace");
  assert.equal(cartStorageEventAction(null, "user_1", "user_1"), "adopt");
  assert.equal(cartStorageEventAction("saveplate_user", "user_1", "user_1"), "adopt");
});

test("priceSyncWrite: namespace berganti sejak fetch dimulai -> hasil dibuang (null)", () => {
  const products = [{ id: "1", rescue_price: 9000, stock: 5 }];
  assert.equal(priceSyncWrite("guest", "user_1", [it("1", 1)], products), null);
  assert.equal(priceSyncWrite("user_1", "guest", [it("1", 1)], products), null);
});

test("priceSyncWrite: namespace sama -> sinkron atas isi storage TERBARU, item yang ditambah saat fetch tetap ada", () => {
  // Item "2" ditambah (di tab mana pun) setelah fetch dimulai; tidak ada di daftar produk -> unavailable, tidak hilang.
  const latest = [it("1", 2, 5, { unit_price: 10000 }), it("2", 1, 5)];
  const products = [{ id: "1", rescue_price: 10000, pricing: { unit_price: 8000 }, stock: 1 }];
  const out = priceSyncWrite("user_1", "user_1", latest, products);
  assert.deepEqual(out.map((i) => [i.id, i.qty, i.unit_price, Boolean(i.unavailable)]), [["1", 1, 8000, false], ["2", 1, undefined, true]]);
});

test("updateSavedCart / loadCartFor: storage rusak (JSON invalid / bukan array) = keranjang kosong, tidak throw", () => {
  for (const raw of ["{invalid json", JSON.stringify({ not: "array" }), "null"]) {
    const storage = createMockLocalStorage();
    storage.setItem("saveplate_cart_user_3", raw);
    global.window = { localStorage: storage };
    assert.deepEqual(loadCartFor("user_3"), []);
    let next;
    assert.doesNotThrow(() => { next = updateSavedCart("user_3", (items) => addItem(items, { id: "9", name: "X", rescue_price: 1, stock: 2 }, 1)); });
    assert.deepEqual(next.map((i) => [i.id, i.qty]), [["9", 1]]);
    assert.deepEqual(JSON.parse(storage.getItem("saveplate_cart_user_3")).map((i) => i.id), ["9"]);
    delete global.window;
  }
});

test("2 tab: B memproses login A sebelum merge A tertulis -> hasil merge tetap bertahan, B tidak pernah menulis", () => {
  const storage = createMockLocalStorage();
  const writes = [];
  const shared = { ...storage, setItem: (k, v) => { writes.push(k); storage.setItem(k, v); }, removeItem: (k) => { writes.push(`rm:${k}`); storage.setItem(k, ""); } };
  global.window = { localStorage: shared };
  saveCartFor("user_1", [it("14", 5), it("13", 1)]); // keranjang akun dari sesi sebelumnya
  saveCartFor("guest", [it("12", 1)]); // ditambah sebagai guest
  writes.length = 0;

  const tabA = { ns: "guest", items: loadCartFor("guest") };
  const tabB = { ns: "guest", items: loadCartFor("guest") };
  const storageOf = (ns) => ({ guest: loadCartFor("guest"), [ns]: loadCartFor(ns) });
  const handleOtherTab = (tab, key) => {
    const live = getCurrentUserNamespace();
    const action = cartStorageEventAction(key, tab.ns, live);
    if (action === "adopt") tab.items = loadCartFor(tab.ns);
    if (action === "namespace") {
      const r = resolveNamespaceChange(tab.ns, live, tab.items, storageOf(live), { merge: false });
      assert.equal(r.write, null, "tab lain tidak menulis");
      assert.deepEqual(r.clearNs, []);
      tab.ns = live;
      tab.items = r.items;
    }
  };

  // 1. A login: saveplate_user tertulis.
  shared.setItem("saveplate_user", JSON.stringify({ id: 1 }));
  // 2. Event storage di B tiba SEBELUM A menulis merge: B memuat key akun yang masih lama.
  handleOtherTab(tabB, "saveplate_user");
  assert.deepEqual(tabB.items.map((i) => i.id), ["14", "13"]);
  // 3. A menggabungkan dari storage dan menulis (sinkron di handler login).
  const r = resolveNamespaceChange(tabA.ns, "user_1", tabA.items, storageOf("user_1"), { merge: true });
  saveCartFor(r.write.ns, r.write.items);
  r.clearNs.forEach((ns) => shared.removeItem(`saveplate_cart_${ns}`));
  tabA.ns = "user_1";
  tabA.items = r.items;
  // 4. Event key keranjang akun tiba di B -> adopsi tanpa menulis.
  handleOtherTab(tabB, "saveplate_cart_user_1");
  handleOtherTab(tabB, "saveplate_cart_guest");

  const merged = [["14", 5], ["13", 1], ["12", 1]];
  const ids = (items) => items.map((i) => [i.id, i.qty]);
  assert.deepEqual(ids(loadCartFor("user_1")), merged, "storage berisi hasil merge");
  assert.deepEqual(ids(tabA.items), merged);
  assert.deepEqual(ids(tabB.items), merged, "B mengadopsi hasil merge");
  assert.deepEqual(loadCartFor("guest"), []);
  assert.deepEqual(writes, ["saveplate_user", "saveplate_cart_user_1", "rm:saveplate_cart_guest"], "hanya A yang menulis");
  // Reload di kedua tab = baca storage.
  assert.deepEqual(ids(loadCartFor(getCurrentUserNamespace())), merged);
  delete global.window;
});
