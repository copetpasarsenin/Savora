import test from "node:test";
import assert from "node:assert/strict";
import { parseCoordPair, coordErrors } from "../src/lib/constants.js";

test("parseCoordPair memecah tempelan koordinat", () => {
  assert.deepEqual(parseCoordPair("-6.9215, 107.607"), ["-6.9215", "107.607"]);
  assert.deepEqual(parseCoordPair(" -6.9,107 "), ["-6.9", "107"]);
  assert.equal(parseCoordPair("-6.9215"), null);
  assert.equal(parseCoordPair("-6,9215".concat(", 107")), null);
});

const pin = { lat: -6.9215, lon: 107.607 };
const bad = (text, value) => coordErrors(text, value).map(Boolean);

test("coordErrors: kolom sama dengan pin (atau semua kosong) = valid", () => {
  assert.deepEqual(bad(["-6.9215", "107.607"], pin), [false, false]);
  assert.deepEqual(bad([" -6.92150 ", "107.607"], pin), [false, false]);
  assert.deepEqual(bad(["", ""], null), [false, false]);
});

test("coordErrors: nilai tidak valid ditandai di kolomnya", () => {
  for (const t of ["", "abc", "-6,92", "-6.9215x", "50", "NaN"]) {
    assert.deepEqual(bad([t, "107.607"], pin), [true, false], `lat "${t}"`);
  }
  assert.deepEqual(bad(["-6.9215", "200"], pin), [false, true]);
  assert.deepEqual(bad(["-6.9215", ""], null), [false, true]);
});

test("coordErrors: angka valid tapi beda dari pin = belum sinkron", () => {
  assert.deepEqual(bad(["-6.9", "107.607"], pin), [true, false]);
  assert.deepEqual(bad(["-6.92150004", "107.607"], pin), [true, false]);
  assert.deepEqual(bad(["-6.9215", "107.607"], null), [true, true]);
  assert.match(coordErrors(["-6.9", "107.607"], pin)[0], /sinkron/);
});
