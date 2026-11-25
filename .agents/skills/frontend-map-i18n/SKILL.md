---
name: frontend-map-i18n
description: >-
  Use this skill when working on Google Maps interactions, OpenStreetMap Nominatim geocoding
  fallback, React Router v7 URL query filter synchronization, X OAuth popup/redirect flow, or
  4-locale i18n translations (ko, ja, en, zh) in Eventer Map's frontend.
---

# Frontend Map, Routing, OAuth UX & 4-Locale i18n (`frontend-map-i18n`)

Covers Eventer Map's specialized client workflows: `@react-google-maps/api` + Nominatim geocoding, URL query filter sync, X OAuth browser flow, and `ko/ja/en/zh` i18n parity.

---

## 1. Google Maps & Nominatim Fallback

- **Map State (`frontend/src/store/useEventStore.ts`)**:
  - Manages `selectedEvent`, `mapBounds`, `mapCenterTarget`, `isPickingVenueLocation`, `venueDraftLocation`, and active filters.
- **Geocoding Resilience (`VenueFormPane.tsx` / `MapPage.tsx`)**:
  - Primary address/place lookup uses Google Maps Places/Geocoder (`@react-google-maps/api`).
  - Preserve the **OpenStreetMap Nominatim** fallback path so venue coordinate picking and address lookup degrade gracefully if Google Places/Geocoder fails or is unavailable.
  - Ensure map pin picking (`isPickingVenueLocation`) restores clean state on cancel, submit, or unmount.

---

## 2. React Router v7 URL Query Filters & X OAuth

- **URL Query Synchronization (`MapPage.tsx` / `AppContent.tsx`)**:
  - Synchronize filter state bidirectionally with URL query parameters: `?start=`, `?end=`, `artistId`, `venueId`, `myAction`, `followingArtists`, `newEventsSince`.
  - Ensure logout (`AuthContext.clearPrivateClientState()`) clears personalized query params/caches (`myAction`, `followingArtists`, `/users/me*`).
- **X OAuth Browser Flow (`frontend/src/lib/xOAuth.ts` & `/auth/x/callback`)**:
  - Supports popup flow communicating via `BroadcastChannel('eventer-map-x-oauth')` AND full-page redirect fallback when popups are blocked.
  - Preserve redirect URI consistency (`http://localhost:3000/auth/x/callback` locally, `https://<domain>/auth/x/callback` in production, plus CloudFront 403/404 -> `/index.html` SPA fallback).

---

## 3. 4-Locale i18n Parity (`ko`, `ja`, `en`, `zh`)

- **Files**:
  - `frontend/src/i18n/locales/ko.json`
  - `frontend/src/i18n/locales/ja.json`
  - `frontend/src/i18n/locales/en.json`
  - `frontend/src/i18n/locales/zh.json`
- **Rules**:
  - Never leave hardcoded UI strings in JSX/TS.
  - Update ALL 4 locale files simultaneously with identical nested key structures.
  - Whenever backend adds/updates `RespondErrorCode(w, status, code, msg)`, add `errors.api.<code>` to all 4 files (read by `frontend/src/lib/apiError.ts`).

### Automated Locale Key Parity Verification
Run this read-only Node.js check whenever touching any locale file or UI text:
```bash
node -e '
const fs = require("fs");
const locales = ["ko", "ja", "en", "zh"];
const flatten = (obj, p = "") => Object.entries(obj).flatMap(([k, v]) => {
  const key = p ? `${p}.${k}` : k;
  return v && typeof v === "object" && !Array.isArray(v) ? flatten(v, key) : [key];
});
const maps = Object.fromEntries(locales.map(l => [l, new Set(flatten(JSON.parse(fs.readFileSync(`frontend/src/i18n/locales/${l}.json`, "utf8"))))]));
const base = maps.ko;
let fail = false;
for (const l of locales) {
  const missing = [...base].filter(k => !maps[l].has(k));
  const extra = [...maps[l]].filter(k => !base.has(k));
  if (missing.length || extra.length) { fail = true; console.error(l, { missing, extra }); }
}
if (!fail) console.log("All 4 locales match (" + base.size + " keys).");
process.exit(fail ? 1 : 0);
'
```

---

## 4. Role Checklists

- **Planner**: Identify map/URL filter interactions, Nominatim fallback impact, OAuth callback routing, and exact i18n key namespaces (`errors.api.*`, `map.*`, `events.*`, etc.).
- **Coder**: Implement map/URL sync and all 4 locale JSONs, then run the locale key parity check + `tsc --noEmit` + tests + build.
- **Reviewer**: Run the 4-locale parity check, scan JSX for hardcoded strings, verify Nominatim fallback is intact, and verify logout clears personalized URL/query state.
