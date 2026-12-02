#!/usr/bin/env node
// Verifies ko/ja/en/zh locale files share identical key sets.
const fs = require("fs");
const path = require("path");

const dir = path.join(__dirname, "../../frontend/src/i18n/locales");
const locales = ["ko", "ja", "en", "zh"];
const flatten = (obj, p = "") =>
  Object.entries(obj).flatMap(([k, v]) => {
    // i18next plural suffixes vary by language (ko has none), so compare base keys.
    const key = (p ? `${p}.${k}` : k).replace(/_(zero|one|two|few|many|other)$/, "");
    return v && typeof v === "object" && !Array.isArray(v) ? flatten(v, key) : [key];
  });

const maps = Object.fromEntries(
  locales.map((l) => [l, new Set(flatten(JSON.parse(fs.readFileSync(path.join(dir, `${l}.json`), "utf8"))))])
);
const base = maps.ko;
let fail = false;
for (const l of locales) {
  const missing = [...base].filter((k) => !maps[l].has(k));
  const extra = [...maps[l]].filter((k) => !base.has(k));
  if (missing.length || extra.length) {
    fail = true;
    console.error(l, { missing, extra });
  }
}
if (!fail) console.log(`All 4 locales match (${base.size} keys).`);
process.exit(fail ? 1 : 0);
