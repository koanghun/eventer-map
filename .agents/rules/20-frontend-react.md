---
trigger: glob
globs: "**/frontend/src/**/*.ts, **/frontend/src/**/*.tsx, **/frontend/src/**/*.css, **/frontend/src/i18n/locales/*.json"
description: Frontend React 18, React Compiler, Orval/TanStack Query v5, Zustand v5, Radix UI, Google Maps, and 4-locale i18n rules.
---

# Frontend React & TypeScript Rules

## 1. Strict State Separation

- **Server State (`Orval` + `TanStack Query v5`)**:
  - Use ONLY auto-generated hooks and API functions in `frontend/src/api/generated/<tag>/` and types in `frontend/src/api/generated/model/`.
  - NEVER write manual `axios` calls for backend endpoints, and NEVER copy server response state into Zustand or redundant `useState`.
- **Client UI State (`Zustand v5`)**:
  - Store only pure client/UI state in `frontend/src/store/` (e.g., `selectedEvent`, `mapBounds`, `mapCenterTarget`, `isPickingVenueLocation`, `venueDraftLocation`, `useToastStore`).
- **Component & Form State (`React Compiler` + `useState`)**:
  - `craco.config.js` enables `babel-plugin-react-compiler` (target `18`); avoid unnecessary manual `useMemo`/`useCallback`.
  - **No `useEffect`/`useLayoutEffect` Outside `src/hooks/**`**: ESLint (`no-restricted-syntax`) blocks `useEffect` and `useLayoutEffect` imports/calls in components, contexts, pages, and stores. Compute derived values during render, reset state via `key` or render-time prev-value adjustment, fetch server state via Orval TanStack Query hooks, and run user-triggered effects inside event handlers; extract genuine external-system synchronization (DOM/window/storage/Maps/OAuth/timers) into a dedicated custom hook in `frontend/src/hooks/`.
  - Write controlled forms with `useState` (+ `sessionStorage` draft persistence for long forms like `EventFormPane.tsx`). Do NOT install or use `react-hook-form`, `@tanstack/react-table`, or `@tanstack/react-virtual`.

## 2. Imports, Queries, Mutations & Error Handling

- **Relative Imports Only**: `frontend/tsconfig.json` sets `"baseUrl": "src"` with NO `@/*` alias. Always use relative paths (`../../api/generated/...`).
- **Autocomplete Queries**: Use `useDebounce(..., 300)`, IME composition guard (`!isComposing`), and `staleTime: 5 * 60 * 1000`.
- **Infinite Lists**: Combine Orval API functions + `get*QueryKey` helpers with `useInfiniteQuery`.
- **Cache Invalidation**: Use `queryClient.invalidateQueries({ queryKey: getGet*QueryKey() })` (include `getGetUsersMeFollowingArtistsEventsQueryKey()` when event or artist-follow state changes; keep `/users/me*` prefix aligned with `AuthContext.clearPrivateClientState()`).
- **Error Toasts**: `frontend/src/lib/axios.ts` handles 403/5xx/network toasts and sets `(error as any)._toastShown = true`. In `onError`/`catch`, ALWAYS call `toast.apiError(err, fallback)` (`useToastStore.ts` + `apiError.ts`), never raw `toast.error(...)`.

## 3. UI, Maps, Routing & 4-Locale i18n

- **UI & Styling**: Reuse `src/components/ui/` (Radix UI, `react-day-picker` v10) and merge classes via `cn()` (`src/lib/utils.ts`).
- **Maps & Geocoding**: Render maps via `@react-google-maps/api`; preserve OpenStreetMap Nominatim fallback when Google Places/Geocoder fails.
- **URL Filter Sync**: Keep React Router v7 query params (`?start=&end=`, `artistId`, `venueId`, `myAction`, `followingArtists`, `newEventsSince`) and `/auth/x/callback` synchronized.
- **i18n Parity**: Never hardcode UI copy. Update all 4 files (`frontend/src/i18n/locales/{ko,ja,en,zh}.json`) with identical keys (including `errors.api.<CODE>`).

## 4. Mandatory Frontend Verification

Before completing frontend work, run and verify:
- `cd frontend && npx tsc --noEmit && npm run lint && CI=true npm test -- --watchAll=false && CI=true npm run build`
