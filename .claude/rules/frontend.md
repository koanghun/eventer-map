---
paths:
  - "frontend/src/**/*.{ts,tsx,css}"
  - "frontend/src/i18n/locales/*.json"
---

# Frontend rules
- Server state: only Orval hooks/functions/query-key helpers from `src/api/generated/`. No manual axios calls; never copy server data into Zustand or redundant `useState`.
- Zustand (`src/store/`): pure client UI state only.
- React Compiler is on: skip needless `useMemo`/`useCallback`.
- `useEffect`/`useLayoutEffect` are banned outside `src/hooks/**` (ESLint). Derive during render, reset via `key`, run effects in event handlers, put external-system sync in a `src/hooks/` custom hook.
- Controlled `useState` forms (long forms persist drafts to `sessionStorage`, see `EventFormPane.tsx`). Don't add `react-hook-form`, `@tanstack/react-table`, `@tanstack/react-virtual`.
- Relative imports only (no `@/*` alias).
- API errors: `toast.apiError(err, fallback)`, never raw `toast.error` (axios interceptor already toasts 403/5xx/network).
- Invalidate with `getGet*QueryKey()`; include `getGetUsersMeFollowingArtistsEventsQueryKey()` when events or artist follows change. Private keys stay under `/users/me*`.
- Autocomplete: `useDebounce(..., 300)`, `!isComposing` IME guard, `staleTime: 5 * 60 * 1000`.
- Reuse `src/components/ui/` (Radix) and merge classes with `cn()`.
- Venue location data (name/address/coords) comes only from OpenStreetMap via `src/lib/placeSearch.ts` (Photon search, Nominatim reverse); never store Google Places content, and never use public Nominatim for autocomplete. Keep URL filter params (`start`, `end`, `category`, `artistId`, `venueId`, `myAction`, `followingArtists`, `newEventsSince`) in sync.
- No hardcoded UI copy: update all 4 locales (`ko`, `ja`, `en`, `zh`) with identical keys, then run `node .claude/scripts/check-i18n.js`.
