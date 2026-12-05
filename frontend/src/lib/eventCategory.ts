import { EventCategory } from '../api/generated/model';

export const EVENT_CATEGORIES = Object.values(EventCategory);

const isEventCategory = (value: string): value is EventCategory =>
    (EVENT_CATEGORIES as string[]).includes(value);

export const toEventCategory = (value: unknown): EventCategory =>
    typeof value === 'string' && isEventCategory(value) ? value : EventCategory.OTHER;

/** URL의 `category=LIVE,EXHIBITION` 값을 정규화합니다. 알 수 없는 값과 중복은 버리고 enum 순서로 정렬합니다. */
export const parseCategoryParam = (raw: string | null): EventCategory[] => {
    if (!raw) return [];
    const picked = new Set(raw.split(','));
    return EVENT_CATEGORIES.filter((c) => picked.has(c));
};

export const serializeCategoryParam = (categories: EventCategory[]): string | null =>
    categories.length > 0 ? EVENT_CATEGORIES.filter((c) => categories.includes(c)).join(',') : null;
