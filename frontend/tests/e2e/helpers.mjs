// Helper bersama tes E2E form tambah produk (bukan file tes; tidak cocok pola *.test.*).
import { chromium } from "playwright";

export const BASE = process.env.BASE_URL || "http://localhost:3000";
const up = await fetch(BASE).then(() => true, () => false);
export const opts = { skip: !up && `server ${BASE} tidak jalan` };

// Buka form tambah produk; browser ditutup otomatis setelah fn selesai.
export async function withForm(fn) {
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

// Datetime-local / time dalam zona waktu lokal browser.
const pad = (n) => String(n).padStart(2, "0");
const localDT = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;

// Isi field wajib langkah 1 lalu masuk ke langkah 2.
export async function fillStep1(page, name = "Roti Alergen E2E") {
  const now = new Date();
  const produced = new Date(now.getTime() - 60 * 60 * 1000);
  await page.getByPlaceholder("Contoh: Nasi Goreng Kampung Spesial").fill(name);
  await page.locator("select").first().selectOption({ index: 1 });
  await page.locator('input[type="time"]').fill(`${pad(produced.getHours())}:${pad(produced.getMinutes())}`);
  await page.locator('input[type="datetime-local"]').first().fill(localDT(new Date(now.getTime() + 6 * 60 * 60 * 1000)));
  await page.getByPlaceholder("45.000").fill("30000");
  await page.getByPlaceholder("22.500").fill("20000");
  await page.locator("#min-price").fill("15000");
  await page.getByPlaceholder("350").fill("200");
  for (const cb of await page.getByRole("group", { name: "Jaminan Kualitas" }).getByRole("checkbox").all()) await cb.check();
  await page.getByRole("button", { name: "Lanjut Penilaian" }).click();
}

// Dari langkah 2 yang sudah valid: Lihat Skor -> Publikasikan, kembalikan body JSON POST /api/products.
export async function publish(page) {
  await page.getByRole("button", { name: "Lihat Skor" }).click();
  const [req] = await Promise.all([
    page.waitForRequest((r) => r.method() === "POST" && /\/api\/products$/.test(r.url())),
    page.getByRole("button", { name: "Publikasikan Produk" }).click(),
  ]);
  return req.postDataJSON();
}
