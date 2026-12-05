import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import ko from './locales/ko.json';
import ja from './locales/ja.json';
import en from './locales/en.json';
import zh from './locales/zh.json';

export const SUPPORTED_LANGUAGES = ['ko', 'ja', 'en', 'zh'] as const;
export type Language = (typeof SUPPORTED_LANGUAGES)[number];
export const DEFAULT_LANGUAGE: Language = 'ja';
const LANGUAGE_STORAGE_KEY = 'language';

function isSupportedLanguage(value: string | null): value is Language {
    return value !== null && (SUPPORTED_LANGUAGES as readonly string[]).includes(value);
}

function getBrowserLanguage(): Language | null {
    if (typeof navigator === 'undefined') return null;
    const candidates = navigator.languages?.length ? navigator.languages : [navigator.language];
    for (const tag of candidates) {
        const primary = tag?.split('-')[0].toLowerCase() ?? null;
        if (isSupportedLanguage(primary)) return primary;
    }
    return null;
}

export function getInitialLanguage(): Language {
    let saved: string | null = null;
    try {
        saved = typeof window !== 'undefined' ? window.localStorage.getItem(LANGUAGE_STORAGE_KEY) : null;
    } catch {
        // Storage blocked: fall through to the browser language
    }
    if (isSupportedLanguage(saved)) return saved;
    return getBrowserLanguage() ?? DEFAULT_LANGUAGE;
}

export function saveLanguage(lang: Language): void {
    try {
        if (typeof window !== 'undefined') {
            window.localStorage.setItem(LANGUAGE_STORAGE_KEY, lang);
        }
    } catch {
        // Ignore storage errors (e.g. private browsing / quota exceeded)
    }
}

i18n
    .use(initReactI18next)
    .init({
        resources: {
            ko: { translation: ko },
            ja: { translation: ja },
            en: { translation: en },
            zh: { translation: zh },
        },
        lng: getInitialLanguage(),
        fallbackLng: DEFAULT_LANGUAGE,
        interpolation: {
            escapeValue: false, // React는 XSS를 자동으로 방지
        },
    });

export default i18n;
