// E2E checklist "Jaminan Kualitas" (B-2) dan pilihan alergen. Butuh dev server jalan:
//   npm run dev  lalu  BASE_URL=http://localhost:3000 node --test tests/e2e/
// PW_CHANNEL=chrome bila browser bawaan Playwright belum di-install.
import test from "node:test";
import assert from "node:assert/strict";
import { chromium } from "playwright";

const BASE = process.env.BASE_URL || "http://localhost:3000";
const up = await fetch(BASE).then(() => true, () => false);

// Buka form tambah produk; browser ditutup otomatis setelah fn selesai.
async function withForm(fn) {
  const browser = await chromium.launch(process.env.PW_CHANNEL ? { channel: process.env.PW_CHANNEL } : {});
  try {
    const page = await browser.newPage();
    // Lewati auth guard tanpa backend: sesi UMKM APPROVED palsu, semua API di-stub kosong.
    await page.addInitScript(() => {
      localStorage.setItem("saveplate_token", "e2e");
      localStorage.setItem("saveplate_user", JSON.stringify({ id: 1, role: "UMKM", verification_status: "APPROVED" }));
    });
    await page.route(/\/api\//, (r) => r.fulfill({ json: { success: true, data: [] } }));
    await page.goto(`${BASE}/produk/tambah`);
    await fn(page);
  } finally {
    await browser.close();
  }
}

const opts = { skip: !up && `server ${BASE} tidak jalan` };

test("checklist Jaminan Kualitas: checkbox asli, bisa dicentang lewat label & keyboard", opts, () => withForm(async (page) => {
  const group = page.getByRole("group", { name: "Jaminan Kualitas" });
  const boxes = group.getByRole("checkbox");
  await boxes.first().waitFor();
  assert.equal(await boxes.count(), 4);
  const next = page.getByRole("button", { name: "Lanjut Penilaian" });
  assert.equal(await next.isDisabled(), true);

  // Klik teks label (bukan kotaknya) harus mencentang.
  await group.getByText("Produk masih dalam kondisi layak konsumsi").click();
  await page.getByRole("checkbox", { name: "Disimpan sesuai standar kebersihan (HACCP)" }).check();
  await page.getByRole("checkbox", { name: /batas aman konsumsi/ }).check();
  assert.equal(await next.isDisabled(), true, "3 dari 4 dicentang: tombol harus tetap nonaktif");

  // Keyboard: fokus + Space.
  const last = page.getByRole("checkbox", { name: /standar keamanan pangan Savora/ });
  await last.focus();
  await page.keyboard.press("Space");
  assert.equal(await last.isChecked(), true);

  // Validasi min_price F7 tetap jadi gerbang walau checklist lengkap (harga dinamis default aktif).
  assert.equal(await next.isDisabled(), true, "min_price kosong: tetap nonaktif");
  await page.getByPlaceholder("22.500").fill("20000");
  await page.locator("#min-price").fill("25000");
  assert.equal(await next.isDisabled(), true, "min_price > rescue: tetap nonaktif");
  await page.locator("#min-price").fill("15000");
  assert.equal(await next.isDisabled(), false, "semua dicentang + harga valid: tombol aktif");

  await last.focus();

  await page.keyboard.press("Space");
  assert.equal(await next.isDisabled(), true, "satu dilepas: tombol nonaktif lagi");
  assert.equal(await page.getByText("Lestari Market").count(), 0);
}));

test("alergen: checkbox asli, pilihan banyak, bisa dipilih lewat nama, label & keyboard", opts, () => withForm(async (page) => {
  const group = page.getByRole("group", { name: "Alergen" });
  const box = (name) => group.getByRole("checkbox", { name, exact: true });
  await box("Telur").waitFor();
  assert.equal(await group.getByRole("checkbox").count(), 6);

  await box("Telur").check();
  await group.getByText("Susu", { exact: true }).click();
  await box("Telur").focus();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  assert.equal(await box("Seafood").evaluate((el) => el === document.activeElement), true);
  await page.keyboard.press("Space");
  for (const name of ["Telur", "Susu", "Seafood"]) assert.equal(await box(name).isChecked(), true, name);
  assert.equal(await box("Kacang").isChecked(), false);

  await page.keyboard.press("Space");
  assert.equal(await box("Seafood").isChecked(), false);
  assert.equal(await box("Telur").isChecked(), true);

  // Pilihan alergen harus sampai ke body POST /api/products (urutan klik dijaga).
  const body = await fillAndPublish(page);
  assert.deepEqual(body.allergens, ["Telur", "Susu"]);
}));

test("alergen: tanpa pilihan, POST tetap mengirim allergens: []", opts, () => withForm(async (page) => {
  await page.getByRole("group", { name: "Alergen" }).getByRole("checkbox").first().waitFor();
  const body = await fillAndPublish(page);
  assert.deepEqual(body.allergens, []);
}));

// Datetime-local / time dalam zona waktu lokal browser.
const pad = (n) => String(n).padStart(2, "0");
const localDT = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;

// Isi field wajib langkah 1-2, publish di langkah 3, kembalikan body JSON POST /api/products.
async function fillAndPublish(page) {
  const now = new Date();
  const produced = new Date(now.getTime() - 60 * 60 * 1000);
  await page.getByPlaceholder("Contoh: Nasi Goreng Kampung Spesial").fill("Roti Alergen E2E");
  await page.locator("select").first().selectOption({ index: 1 });
  await page.locator('input[type="time"]').fill(`${pad(produced.getHours())}:${pad(produced.getMinutes())}`);
  await page.locator('input[type="datetime-local"]').first().fill(localDT(new Date(now.getTime() + 6 * 60 * 60 * 1000)));
  await page.getByPlaceholder("45.000").fill("30000");
  await page.getByPlaceholder("22.500").fill("20000");
  await page.locator("#min-price").fill("15000");
  await page.getByPlaceholder("350").fill("200");
  for (const cb of await page.getByRole("group", { name: "Jaminan Kualitas" }).getByRole("checkbox").all()) await cb.check();
  await page.getByRole("button", { name: "Lanjut Penilaian" }).click();

  await page.getByRole("button", { name: /^Baik \(Utuh/ }).click();
  await page.locator("label", { hasText: "Sesuai SOP (Suhu" }).locator("> div").click();
  await page.locator("label", { hasText: "Saya memastikan makanan" }).locator("> div").click();
  await page.getByRole("button", { name: "Lihat Skor" }).click();

  const [req] = await Promise.all([
    page.waitForRequest((r) => r.method() === "POST" && /\/api\/products$/.test(r.url())),
    page.getByRole("button", { name: "Publikasikan Produk" }).click(),
  ]);
  return req.postDataJSON();
}
