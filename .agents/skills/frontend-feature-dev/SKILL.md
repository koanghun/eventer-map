---
name: frontend-feature-dev
description: >-
  Use this skill when building or refactoring React UI components, pages, forms, infinite lists,
  TanStack Query v5 hooks, Zustand stores, or API error handling in Eventer Map's frontend.
---

# Frontend Feature Development (`frontend-feature-dev`)

Eventer Map's frontend (`frontend/`) pairs **Orval-generated TanStack Query v5 hooks** with **React 18 + React Compiler (`craco.config.js`)** and **Zustand v5**.

---

## 1. Architecture & State Separation

1. **Server State -> Orval + TanStack Query v5 (`src/api/generated/`)**:
   - Use ONLY generated hooks (`useGet*`, `usePost*`, etc.), raw API functions (`listEventThreads`), query key helpers (`getGet*QueryKey()`), and TS models (`src/api/generated/model`).
   - NEVER call `axios` manually for backend endpoints, NEVER edit `src/api/generated/**`, and NEVER mirror server data in Zustand.
2. **Client UI State -> Zustand v5 (`src/store/`)**:
   - Pure client state only (`selectedEvent`, `mapBounds`, `mapCenterTarget`, `isPickingVenueLocation`, `venueDraftLocation`, `useToastStore`).
3. **Forms & Local State -> React Compiler + `useState`**:
   - `babel-plugin-react-compiler` (`target: '18'`) is active: avoid redundant `useMemo`/`useCallback`.
   - Use controlled `useState` inputs; preserve long form drafts in `sessionStorage` when appropriate (`EventFormPane.tsx` pattern).
   - Do NOT install or use `react-hook-form`, `@tanstack/react-table`, or `@tanstack/react-virtual`.
4. **Imports**:
   - `frontend/tsconfig.json` has `"baseUrl": "src"` and NO `@/*` alias — always use relative paths (`../../api/generated/...`).

---

## 2. Implementation Patterns

### Autocomplete Search (Debounce + IME Guard + Cache)
```tsx
const [query, setQuery] = useState('');
const [debouncedQuery] = useDebounce(query.trim(), 300);
const [isComposing, setIsComposing] = useState(false);

const { data } = useGetVenuesSearch(
  { query: debouncedQuery, limit: 10 },
  {
    query: {
      enabled: !isComposing && debouncedQuery.length >= 1,
      staleTime: 5 * 60 * 1000,
      gcTime: 10 * 60 * 1000,
    },
  }
);
```

### Cursor-Based Infinite Scroll (`useInfiniteQuery`)
```tsx
const threadsQueryKey = getListEventThreadsQueryKey(eventId, { limit: 20 });
const threadsQuery = useInfiniteQuery({
  queryKey: threadsQueryKey,
  queryFn: ({ pageParam, signal }) =>
    listEventThreads(eventId, { limit: 20, cursor: pageParam }, undefined, signal),
  initialPageParam: undefined as string | undefined,
  getNextPageParam: (lastPage) => lastPage.nextCursor ?? undefined,
  enabled: !!eventId,
});
```

### Mutations, Query Invalidation & Error Localization
- `src/lib/axios.ts` already shows global toasts for 403/5xx/network errors and sets `(error as any)._toastShown = true`.
- ALWAYS handle errors in `onError`/`catch` with **`toast.apiError(err, fallback)`** (`src/store/useToastStore.ts` + `src/lib/apiError.ts`) — never call raw `toast.error(...)` on API failures.
- Invalidate related keys with `getGet*QueryKey()` (include `getGetUsersMeFollowingArtistsEventsQueryKey()` when events or artist follows mutate), and ensure private query keys stay under `/users/me*` so `AuthContext.clearPrivateClientState()` purges them on logout/withdrawal.

### UI Primitives
- Reuse `src/components/ui/` (Radix UI Dialog/Popover/Select/ScrollArea, `react-day-picker` v10) and `src/components/common/`. Merge Tailwind classes with `cn()` from `src/lib/utils.ts`.

---

## 3. Verification & Role Checklists

```bash
cd frontend && npx tsc --noEmit && CI=true npm test -- --watchAll=false && CI=true npm run build
```

- **Planner**: Confirm whether needed Orval hooks exist (if not, require `backend-api-contract` first), plan query keys to invalidate, identify Zustand vs local state, and list i18n keys.
- **Coder**: Use Orval hooks/types with relative imports, add IME guards on search inputs, use `toast.apiError`, update all 4 locale JSONs, and run `tsc`, Jest tests, and `npm run build`.
- **Reviewer**: Check for raw `axios`/hand-written fetchers, `@/*` alias imports, server state leaked into Zustand, raw `toast.error` causing duplicate toasts, missing cache invalidations, or React Compiler anti-patterns.
