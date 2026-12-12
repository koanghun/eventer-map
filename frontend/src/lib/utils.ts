import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"
import type { Locale } from "date-fns"
import { enUS, ja, ko, zhCN } from "date-fns/locale"
import { EVENT_TIME_ZONE, parseEventDateTime } from "./eventTime"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function normalizeVenueName(value: string): string {
  return value.normalize('NFKC').toLowerCase().replace(/\s+/g, '');
}

/**
 * Profile images are stored either as absolute URLs or as same-origin paths
 * (/artists/profiles/..., /users/profiles/...) served through CloudFront; resolve the latter against this origin.
 */
export function getSafeImageUrl(rawUrl?: string | null): string | null {
  const trimmed = rawUrl?.trim();
  // "//host" and "/\host" are protocol-relative to browsers, not same-origin paths.
  if (trimmed?.startsWith('/') && !/^\/[/\\]/.test(trimmed)) {
    return getSafeExternalUrl(new URL(trimmed, window.location.origin).toString());
  }
  return getSafeExternalUrl(rawUrl);
}

/**
 * Validate external URLs to allow only http/https protocols and block XSS schemes (e.g. javascript:, data:).
 */
export function getSafeExternalUrl(rawUrl?: string | null): string | null {
  if (!rawUrl) return null;
  const trimmed = rawUrl.trim();
  if (!trimmed) return null;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
      return parsed.toString();
    }
    return null;
  } catch {
    return null;
  }
}

const LOCALE_MAP: Record<string, string> = {
  ko: 'ko-KR',
  ja: 'ja-JP',
  en: 'en-US',
  zh: 'zh-CN',
};

const DATE_FNS_LOCALE_MAP: Record<string, Locale> = {
  ko,
  ja,
  en: enUS,
  zh: zhCN,
};

export function getLocaleTag(lang?: string): string {
  const prefix = lang?.toLowerCase().split('-')[0];
  return (prefix && LOCALE_MAP[prefix]) || 'ja-JP';
}

export function getDateFnsLocale(lang?: string): Locale {
  const prefix = lang?.toLowerCase().split('-')[0];
  return (prefix && DATE_FNS_LOCALE_MAP[prefix]) || ko;
}

export function isValidEventTime(iso?: string | null): iso is string {
  if (!iso) return false;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return false;
  return d.getSeconds() !== 59;
}

type EventTimeFields = {
  eventType?: string;
  endDate?: string;
  date?: string;
  startTime?: string;
  openingTime?: string;
  endTime?: string;
};

function getEventDateObj(event?: EventTimeFields | null): Date | null {
  if (!event) return null;
  if (event.date && /^\d{4}-\d{2}-\d{2}$/.test(event.date)) {
    const parsed = parseEventDateTime(event.date);
    if (!Number.isNaN(parsed.getTime())) {
      return parsed;
    }
  }
  const iso = event.startTime || event.openingTime || event.endTime;
  if (!iso) return null;
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : d;
}

export function formatLocalizedDate(
  event: EventTimeFields | null | undefined,
  lang?: string,
  includeYear = true
): string | null {
  const dateObj = getEventDateObj(event);
  if (!dateObj) return null;
  return dateObj.toLocaleDateString(
    getLocaleTag(lang),
    includeYear
      ? { timeZone: EVENT_TIME_ZONE, year: 'numeric', month: 'short', day: 'numeric' }
      : { timeZone: EVENT_TIME_ZONE, month: 'short', day: 'numeric' }
  );
}

function formatLocalizedDateTime(
  iso?: string | null,
  lang?: string,
  includeYear = false
): string | null {
  if (!isValidEventTime(iso)) return null;
  return new Date(iso).toLocaleString(getLocaleTag(lang), {
    timeZone: EVENT_TIME_ZONE,
    ...(includeYear ? { year: 'numeric' } : {}),
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function formatLocalizedTime(iso?: string | null, lang?: string): string | null {
  if (!isValidEventTime(iso)) return null;
  return new Date(iso).toLocaleTimeString(getLocaleTag(lang), {
    timeZone: EVENT_TIME_ZONE,
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function formatEventTimeRange(
  event: EventTimeFields | null | undefined,
  lang?: string,
  includeYear = false
): { formattedDate: string | null; formattedStart: string | null; formattedEnd: string | null } {
  const formattedStart = formatLocalizedDateTime(event?.startTime, lang, includeYear);
  const formattedEnd = formattedStart
    ? formatLocalizedTime(event?.endTime, lang)
    : formatLocalizedDateTime(event?.endTime, lang, includeYear);
  const formattedDate = formatLocalizedDate(event, lang, includeYear);
  return { formattedDate, formattedStart, formattedEnd };
}

function formatDateOnly(dateStr: string | undefined, lang?: string, includeYear = true): string | null {
  if (!dateStr || !/^\d{4}-\d{2}-\d{2}$/.test(dateStr)) return null;
  const d = parseEventDateTime(dateStr);
  if (Number.isNaN(d.getTime())) return null;
  return d.toLocaleDateString(
    getLocaleTag(lang),
    includeYear ? { timeZone: EVENT_TIME_ZONE, year: 'numeric', month: 'short', day: 'numeric' } : { timeZone: EVENT_TIME_ZONE, month: 'short', day: 'numeric' }
  );
}

/** 기간 이벤트(PERIOD)의 개최 기간과 매일 영업시간. 단일 이벤트면 null. */
export function formatEventPeriod(
  event: EventTimeFields | null | undefined,
  lang?: string,
  includeYear = true
): { dateRange: string; hours: string | null } | null {
  if (event?.eventType !== 'PERIOD') return null;
  const start = formatDateOnly(event.date, lang, includeYear);
  const end = formatDateOnly(event.endDate, lang, includeYear);
  if (!start) return null;
  const dateRange = end && end !== start ? `${start} ~ ${end}` : start;
  const open = formatLocalizedTime(event.startTime, lang);
  const close = formatLocalizedTime(event.endTime, lang);
  const hours = open || close ? `${open ?? ''}–${close ?? ''}` : null;
  return { dateRange, hours };
}
