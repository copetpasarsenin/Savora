// E2E langkah 2 "Penilaian Kelayakan" + upload foto (langkah 1): kontrol form asli,
// role & nama aksesibel, navigasi keyboard, dan payload POST yang tidak berubah.
// Jalankan: BASE_URL=http://localhost:3000 PW_CHANNEL=chrome node --test tests/e2e/
import test from "node:test";
import assert from "node:assert/strict";
import { withForm, opts, fillStep1, publish } from "./helpers.mjs";

const GATES = ["Ada Jamur atau Lendir", "Aroma Tidak Normal", "Kemasan Bocor Parah", "Cold Chain Terputus"];
const CLEAN = ["Tidak terdapat debu", "Tidak terdapat rambut", "Wadah bersih & kering", "Petugas menggunakan sarung tangan"];
const RADIOS = {
  "1. Kondisi Kemasan": ["Baik (Utuh, Bersih, Tidak Cacat)", "Standar (Ada Cacat Minor)", "Rusak (Bocor/Robek/Rusak Parah)"],
  "3. Aroma": ["Segar & Wangi Khas", "Normal (Tanpa Bau Asing)", "Aroma Berkurang"],
  "4. Suhu Penyimpanan": ["Dingin (Chilled, <10°C)", "Suhu Ruang (20-25°C)", "Panas (Hot Holding, >60°C)"],
  "5. Kesesuaian Penyimpanan dengan SOP": ["Sesuai SOP (Suhu & kondisi sesuai standar)", "Tidak Sesuai SOP (Ada penyimpangan)"],
};
const CONFIRM = "Saya memastikan makanan masih aman dan layak dikonsumsi sesuai standar SavePlate Food Rescue Platform.";

// Body POST yang direkam dari versi sebelum perubahan (div palsu) untuk skenario yang sama.
// Waktu dinormalisasi karena bergantung jam tes.
const PAYLOAD_BEFORE = {
  umkm_id: 1, name: "Roti Step2 E2E", category: "Makanan Siap Saji", description: "", photo_url: "",
  original_price: 30000, rescue_price: 20000, min_price: 15000, dynamic_pricing_enabled: true, stock: 1,
  weight_per_portion: 200, pickup_address: "Alamat UMKM", packaging_condition: "Standar", storage_method: "Sesuai",
  production_time: "<time>", expires_at: "<time>", pickup_deadline: "<time>", tags: [], allergens: [], status: "Aktif",
};

const step2 = (page) => page.locator("main main .col-span-3").first();
const isFocused = (loc) => loc.evaluate((el) => el === document.activeElement);

test("langkah 2: semua kontrol punya role & nama aksesibel yang benar", opts, () => withForm(async (page) => {
  await fillStep1(page);
  const s2 = step2(page);
  await s2.getByRole("checkbox").first().waitFor();
  assert.equal(await s2.getByRole("checkbox").count(), 11, "11 checkbox asli");
  assert.equal(await s2.locator("[onclick], div[role]").count(), 0);

  const gates = s2.getByRole("group", { name: "Pemeriksaan Keamanan Kritis" });
  for (const name of GATES) {
    const cb = gates.getByRole("checkbox", { name, exact: true });
    assert.equal(await cb.count(), 1, name);
    assert.match(await cb.getAttribute("aria-describedby"), /-desc$/);
  }
  const clean = s2.getByRole("group", { name: "7. Checklist Kebersihan" });
  for (const name of CLEAN) assert.equal(await clean.getByRole("checkbox", { name, exact: true }).count(), 1, name);
  assert.equal(await s2.getByRole("group", { name: "6. Bebas Kontaminasi" }).getByRole("checkbox", { name: "Bebas Kontaminasi", exact: true }).count(), 1);
  assert.equal(await s2.getByRole("group", { name: "8. Karakteristik Produk" }).getByRole("checkbox", { name: "Produk Berkuah atau Mengandung Saus", exact: true }).count(), 1);
  assert.equal(await s2.getByRole("checkbox", { name: CONFIRM, exact: true }).count(), 1);

  for (const [group, names] of Object.entries(RADIOS)) {
    const radios = s2.getByRole("group", { name: group }).getByRole("radio");
    assert.equal(await radios.count(), names.length, group);
    const groupNames = new Set(await radios.evaluateAll((els) => els.map((e) => e.name)));
    assert.equal(groupNames.size, 1, `${group}: satu atribut name`);
    for (const name of names) assert.equal(await s2.getByRole("group", { name: group }).getByRole("radio", { name, exact: true }).count(), 1, name);
  }
  assert.equal(await s2.getByRole("slider", { name: "2. Penampilan Makanan" }).count(), 1);
}));

test("langkah 2: urutan Tab mengunjungi tiap kontrol sekali, satu tab stop per grup radio", opts, () => withForm(async (page) => {
  await fillStep1(page);
  const s2 = step2(page);
  const order = [
    ...GATES.map((n) => s2.getByRole("checkbox", { name: n, exact: true })),
    s2.getByRole("radio", { name: RADIOS["1. Kondisi Kemasan"][0] }),
    s2.getByRole("slider", { name: "2. Penampilan Makanan" }),
    s2.getByRole("radio", { name: RADIOS["3. Aroma"][0] }),
    s2.getByRole("radio", { name: RADIOS["4. Suhu Penyimpanan"][0] }),
    s2.getByRole("radio", { name: RADIOS["5. Kesesuaian Penyimpanan dengan SOP"][0] }),
    s2.getByRole("checkbox", { name: "Bebas Kontaminasi", exact: true }),
    ...CLEAN.map((n) => s2.getByRole("checkbox", { name: n, exact: true })),
    s2.getByRole("checkbox", { name: "Produk Berkuah atau Mengandung Saus", exact: true }),
    s2.getByRole("checkbox", { name: CONFIRM, exact: true }),
    s2.getByRole("button", { name: "Kembali" }),
  ];
  await order[0].focus();
  for (let i = 1; i < order.length; i++) {
    await page.keyboard.press("Tab");
    assert.equal(await isFocused(order[i]), true, `Tab ke-${i}`);
  }
}));

test("langkah 2: centang & pilih lewat keyboard, panah berpindah dalam grup radio", opts, () => withForm(async (page) => {
  await fillStep1(page);
  const s2 = step2(page);

  // Gerbang keamanan: Space mencentang, peringatan role=alert muncul, Space lagi melepas.
  const mold = s2.getByRole("checkbox", { name: "Ada Jamur atau Lendir", exact: true });
  await mold.focus();
  await page.keyboard.press("Space");
  assert.equal(await mold.isChecked(), true);
  assert.equal(await s2.getByRole("alert").count(), 1);
  await page.keyboard.press("Space");
  assert.equal(await mold.isChecked(), false);
  assert.equal(await s2.getByRole("alert").count(), 0);

  // Klik teks label juga mencentang (dulu hanya kotak kecilnya).
  await s2.getByText("Tidak terdapat rambut", { exact: true }).click();
  assert.equal(await s2.getByRole("checkbox", { name: "Tidak terdapat rambut" }).isChecked(), true);

  // Radio aroma: panah bawah memilih berikutnya, berputar di ujung; panah atas kembali.
  const aroma = (i) => s2.getByRole("radio", { name: RADIOS["3. Aroma"][i], exact: true });
  await aroma(0).focus();
  await page.keyboard.press("Space");
  assert.equal(await aroma(0).isChecked(), true);
  await page.keyboard.press("ArrowDown");
  assert.equal(await aroma(1).isChecked(), true);
  assert.equal(await isFocused(aroma(1)), true);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  assert.equal(await aroma(0).isChecked(), true, "berputar ke opsi pertama");
  await page.keyboard.press("ArrowUp");
  assert.equal(await aroma(2).isChecked(), true);
  assert.equal(await s2.getByRole("radio", { checked: true }).count(), 1, "grup lain tidak ikut terpilih");

  // Kemasan (pil): panah kanan dari opsi pertama memilih "Standar".
  const pack = (i) => s2.getByRole("radio", { name: RADIOS["1. Kondisi Kemasan"][i], exact: true });
  await pack(0).focus();
  await page.keyboard.press("ArrowRight");
  assert.equal(await pack(1).isChecked(), true);
  assert.equal(await pack(0).isChecked(), false);
}));

test("langkah 2: fokus terlihat di checkbox, radio bulat, dan pil kemasan", opts, () => withForm(async (page) => {
  await fillStep1(page);
  const s2 = step2(page);
  // transition-all ikut menganimasikan outline: tunggu selesai sebelum membaca gaya.
  const outline = (loc) => loc.evaluate(async (el) => {
    await Promise.all(el.getAnimations().map((a) => a.finished));
    const s = getComputedStyle(el);
    return `${s.outlineStyle} ${s.outlineWidth}`;
  });

  const cb = s2.getByRole("checkbox", { name: "Bebas Kontaminasi", exact: true });
  await s2.getByRole("radio", { name: RADIOS["5. Kesesuaian Penyimpanan dengan SOP"][0] }).focus();
  await page.keyboard.press("Tab");
  assert.equal(await isFocused(cb), true);
  assert.equal(await outline(cb), "solid 2px");

  const dot = s2.getByRole("radio", { name: RADIOS["4. Suhu Penyimpanan"][0] });
  await s2.getByRole("radio", { name: RADIOS["3. Aroma"][0] }).focus();
  await page.keyboard.press("Tab");
  assert.equal(await isFocused(dot), true);
  assert.equal(await outline(dot), "solid 2px");

  const pill = s2.getByRole("radio", { name: RADIOS["1. Kondisi Kemasan"][0] });
  await s2.getByRole("checkbox", { name: "Cold Chain Terputus" }).focus();
  await page.keyboard.press("Tab");
  assert.equal(await isFocused(pill), true);
  assert.equal(await outline(pill.locator("xpath=..")), "solid 2px", "cincin fokus di label pil");
}));

test("langkah 2: diisi hanya dengan keyboard, payload POST identik dengan sebelum perubahan", opts, () => withForm(async (page) => {
  await fillStep1(page, "Roti Step2 E2E");
  const s2 = step2(page);
  const next = s2.getByRole("button", { name: "Lihat Skor" });
  assert.equal(await next.isDisabled(), true);

  // Gerbang dicentang lalu dilepas: tidak boleh bocor ke payload.
  await s2.getByRole("checkbox", { name: "Ada Jamur atau Lendir" }).focus();
  await page.keyboard.press("Space");
  await page.keyboard.press("Space");

  await s2.getByRole("radio", { name: RADIOS["1. Kondisi Kemasan"][0] }).focus();
  await page.keyboard.press("ArrowRight"); // Standar
  await s2.getByRole("radio", { name: RADIOS["3. Aroma"][1] }).focus();
  await page.keyboard.press("Space");
  await s2.getByRole("radio", { name: RADIOS["4. Suhu Penyimpanan"][0] }).focus();
  await page.keyboard.press("Space");
  await s2.getByRole("radio", { name: RADIOS["5. Kesesuaian Penyimpanan dengan SOP"][0] }).focus();
  await page.keyboard.press("Space");
  for (const name of ["Bebas Kontaminasi", CLEAN[0], CLEAN[2], "Produk Berkuah atau Mengandung Saus"]) {
    await s2.getByRole("checkbox", { name, exact: true }).focus();
    await page.keyboard.press("Space");
  }
  assert.equal(await next.isDisabled(), true, "belum konfirmasi: tetap nonaktif");
  await s2.getByRole("checkbox", { name: CONFIRM }).focus();
  await page.keyboard.press("Space");
  assert.equal(await next.isDisabled(), false);

  const body = await publish(page);
  for (const k of ["production_time", "expires_at", "pickup_deadline"]) body[k] = body[k] ? "<time>" : body[k];
  assert.deepEqual(body, PAYLOAD_BEFORE);
}));

test("upload foto: input file asli berlabel, dibuka dengan Enter/Space, hapus berlabel & fokus kembali", opts, () => withForm(async (page) => {
  const input = page.getByLabel("Upload foto produk");
  await input.waitFor({ state: "attached" });
  assert.equal(await input.getAttribute("type"), "file");

  await input.focus();
  const label = input.locator("xpath=..");
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Tab"); // fokus dari keyboard agar :focus-visible aktif
  assert.equal(await isFocused(input), true);
  assert.equal(await label.evaluate(async (el) => { await Promise.all(el.getAnimations().map((a) => a.finished)); return getComputedStyle(el).outlineStyle; }), "solid", "fokus terlihat");
  for (const key of ["Enter", "Space"]) {
    const [chooser] = await Promise.all([page.waitForEvent("filechooser"), page.keyboard.press(key)]);
    if (key === "Space") {
      // PNG 1x1 transparan.
      const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=", "base64");
      await chooser.setFiles({ name: "foto.png", mimeType: "image/png", buffer: png });
    }
  }
  await page.getByRole("img", { name: "Pratinjau foto produk" }).first().waitFor();
  const remove = page.getByRole("button", { name: "Hapus foto produk" });
  assert.equal(await page.getByLabel("Ganti foto produk").count(), 1);

  await page.keyboard.press("Tab");
  assert.equal(await isFocused(remove), true, "Tab dari input ke tombol hapus");
  await page.keyboard.press("Enter");
  assert.equal(await remove.count(), 0);
  assert.equal(await isFocused(page.getByLabel("Upload foto produk")), true, "fokus kembali ke input");
}));
