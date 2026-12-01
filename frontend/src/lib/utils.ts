import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"
import type { Locale } from "date-fns"
import { enUS, ja, ko, zhCN } from "date-fns/locale"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function normalizeVenueName(value: string): string {
  return value.normalize('NFKC').toLowerCase().replace(/\s+/g, '');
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
  date?: string;
  startTime?: string;
  openingTime?: string;
  endTime?: string;
};

function getEventDateObj(event?: EventTimeFields | null): Date | null {
  if (!event) return null;
  if (event.date && /^\d{4}-\d{2}-\d{2}$/.test(event.date)) {
    const parsed = new Date(`${event.date}T00:00:00`);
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
      ? { year: 'numeric', month: 'short', day: 'numeric' }
      : { month: 'short', day: 'numeric' }
  );
}

function formatLocalizedDateTime(
  iso?: string | null,
  lang?: string,
  includeYear = false
): string | null {
  if (!isValidEventTime(iso)) return null;
  return new Date(iso).toLocaleString(getLocaleTag(lang), {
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
