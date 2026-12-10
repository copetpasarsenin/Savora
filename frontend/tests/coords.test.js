import test from "node:test";
import assert from "node:assert/strict";
import { parseCoordPair } from "../src/lib/constants.js";

test("parseCoordPair memecah tempelan koordinat", () => {
  assert.deepEqual(parseCoordPair("-6.9215, 107.607"), ["-6.9215", "107.607"]);
  assert.deepEqual(parseCoordPair(" -6.9,107 "), ["-6.9", "107"]);
  assert.equal(parseCoordPair("-6.9215"), null);
  assert.equal(parseCoordPair("-6,9215".concat(", 107")), null);
});
