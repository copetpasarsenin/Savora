import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { useHydrated, getClientSnapshot, getServerSnapshot } from "../src/lib/useHydrated.js";

function SubmitButton() {
  const hydrated = useHydrated();
  return createElement("button", { type: "submit", disabled: !hydrated }, "Masuk");
}

test("render server: tombol submit disabled sebelum hidrasi", () => {
  const html = renderToString(createElement(SubmitButton));
  assert.match(html, /<button[^>]*disabled=""/);
});

test("snapshot: server/hidrasi = false, client sesudah mount = true", () => {
  assert.equal(getServerSnapshot(), false);
  assert.equal(getClientSnapshot(), true);
});

// Penjaga regresi: setiap form berisi password wajib method="post" dan submit menunggu hidrasi.
// Form ganti password di admin/pengaturan masih dikomentari (TODO /me/password); tambahkan saat diaktifkan.
const PASSWORD_FORMS = [
  "src/app/(auth)/login/page.js",
  "src/app/(auth)/register/page.js",
];

for (const file of PASSWORD_FORMS) {
  test(`${file}: form password method="post" + submit disabled sebelum hidrasi`, () => {
    const src = readFileSync(new URL(`../${file}`, import.meta.url), "utf8");
    assert.match(src, /useHydrated\(\)/);
    const forms = src.match(/<form[^>]*>/g) || [];
    assert.ok(forms.length > 0, "form tidak ditemukan");
    for (const f of forms) assert.match(f, /method="post"/);
    assert.match(src, /type="submit"[\s\S]{0,80}disabled=\{[^}]*!hydrated\}/);
  });
}
