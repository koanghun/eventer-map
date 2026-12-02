---
trigger: glob
globs: "**/frontend/src/**/*.ts, **/frontend/src/**/*.tsx, **/frontend/src/**/*.css, **/frontend/src/i18n/locales/*.json"
description: Frontend React 18, React Compiler, Orval/TanStack Query v5, Zustand v5, Radix UI, Maps, X OAuth, and 4-locale i18n rules.
---

# Frontend rules
- Server state: only Orval hooks/functions/query-key helpers from `src/api/generated/`. No manual `axios` calls; never copy server data into Zustand or redundant `useState`.
- Zustand (`src/store/`): pure client UI state only (`selectedEvent`, `mapBounds`, `mapCenterTarget`, `isPickingVenueLocation`, `venueDraftLocation`, `useToastStore`).
- React Compiler (`craco.config.js`, target `18`) is on: skip needless `useMemo`/`useCallback`.
- `useEffect`/`useLayoutEffect` are banned outside `src/hooks/**` (ESLint `no-restricted-syntax`). Derive during render, reset via `key`, run effects in event handlers, put external-system sync in a `src/hooks/` custom hook.
- Controlled `useState` forms (long forms persist drafts to `sessionStorage`, see `EventFormPane.tsx`). Do not add `react-hook-form`, `@tanstack/react-table`, or `@tanstack/react-virtual`.
- Relative imports only (`tsconfig.json` has `"baseUrl": "src"` and no `@/*` alias).
- API errors: `toast.apiError(err, fallback)`, never raw `toast.error` (`axios.ts` already toasts 403/5xx/network).
- Invalidate with `getGet*QueryKey()`; include `getGetUsersMeFollowingArtistsEventsQueryKey()` when events or artist follows change. Private keys stay under `/users/me*` so `AuthContext.clearPrivateClientState()` purges them.
- Autocomplete: `useDebounce(..., 300)`, `!isComposing` IME guard, `staleTime: 5 * 60 * 1000`.
- Reuse `src/components/ui/` (Radix) and merge classes with `cn()`.
- Keep the OpenStreetMap Nominatim fallback when Google Places/Geocoder fails; keep URL filter params (`start`, `end`, `artistId`, `venueId`, `myAction`, `followingArtists`, `newEventsSince`) in sync.
- X OAuth (`src/lib/xOAuth.ts`, `/auth/x/callback`): same-tab redirect only (no popup due to X COOP header).
- No hardcoded UI copy: update all 4 locales (`ko`, `ja`, `en`, `zh`) with identical keys, then run `node .agents/scripts/check-i18n.js`.
