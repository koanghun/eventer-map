#!/usr/bin/env node
// Verifies ko/ja/en/zh locale files share identical key sets and cover every backend error code.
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
const codes = ["handler", "middleware"]
  .map((d) => path.join(__dirname, "../../backend/internal", d))
  .flatMap((d) => fs.readdirSync(d).map((f) => path.join(d, f)))
  .filter((f) => f.endsWith(".go") && !f.endsWith("_test.go") && !f.endsWith(".gen.go"))
  .flatMap((f) => [
    ...fs
      .readFileSync(f, "utf8")
      .matchAll(/(?:RespondErrorCode\(\s*w,\s*[\w.]+,\s*|\{\w+\.Err\w+, |code: +|"code": *)"([A-Z][A-Z0-9_]+)"/g),
  ].map((m) => m[1]));
const untranslated = [...new Set(codes)].filter((c) => !base.has(`errors.api.${c}`));
if (untranslated.length) {
  fail = true;
  console.error("error codes without errors.api.<code>", untranslated);
}
if (!fail) console.log(`All 4 locales match (${base.size} keys).`);
process.exit(fail ? 1 : 0);
