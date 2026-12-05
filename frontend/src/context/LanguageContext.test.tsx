import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { I18nextProvider } from 'react-i18next';
import i18n, { DEFAULT_LANGUAGE, getInitialLanguage } from '../i18n/config';
import { LanguageProvider, useLanguage } from './LanguageContext';

function LanguageConsumer() {
    const { language, changeLanguage } = useLanguage();
    return (
        <div>
            <span data-testid="current-lang">{language}</span>
            <button type="button" onClick={() => changeLanguage('en')}>
                English
            </button>
            <button type="button" onClick={() => changeLanguage('zh')}>
                Chinese
            </button>
        </div>
    );
}

describe('LanguageContext & i18n synchronous initialization', () => {
    beforeEach(async () => {
        localStorage.clear();
        await i18n.changeLanguage(DEFAULT_LANGUAGE);
    });

    it('getInitialLanguage reads valid saved locales and falls back to ja on invalid values or storage errors', () => {
        const languagesSpy = jest.spyOn(window.navigator, 'languages', 'get').mockReturnValue(['fr-FR']);
        expect(getInitialLanguage()).toBe('ja');

        localStorage.setItem('language', 'ko');
        expect(getInitialLanguage()).toBe('ko');

        localStorage.setItem('language', 'fr');
        expect(getInitialLanguage()).toBe('ja');

        const spy = jest.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
            throw new Error('storage blocked');
        });
        expect(getInitialLanguage()).toBe('ja');
        spy.mockRestore();
        languagesSpy.mockRestore();
    });

    it('falls back to the browser language when nothing is saved, and a saved choice still wins', () => {
        const languagesSpy = jest.spyOn(window.navigator, 'languages', 'get');

        languagesSpy.mockReturnValue(['fr-FR', 'ko-KR', 'en-US']);
        expect(getInitialLanguage()).toBe('ko');

        languagesSpy.mockReturnValue(['zh-TW']);
        expect(getInitialLanguage()).toBe('zh');

        languagesSpy.mockReturnValue(['EN-gb']);
        expect(getInitialLanguage()).toBe('en');

        languagesSpy.mockReturnValue(['fr-FR', 'de-DE']);
        expect(getInitialLanguage()).toBe('ja');

        languagesSpy.mockReturnValue(['ko-KR']);
        localStorage.setItem('language', 'en');
        expect(getInitialLanguage()).toBe('en');

        languagesSpy.mockRestore();
    });

    it('initializes i18n/config synchronously from localStorage without an initial ja flash', () => {
        localStorage.setItem('language', 'ko');

        jest.isolateModules(() => {
            const isolatedI18n = require('../i18n/config').default;
            expect(isolatedI18n.language).toBe('ko');
        });
    });

    it('reads saved language synchronously in LanguageProvider and updates i18n + localStorage inside changeLanguage', () => {
        localStorage.setItem('language', 'ko');

        render(
            <I18nextProvider i18n={i18n}>
                <LanguageProvider>
                    <LanguageConsumer />
                </LanguageProvider>
            </I18nextProvider>
        );

        expect(screen.getByTestId('current-lang')).toHaveTextContent('ko');
        expect(document.documentElement.lang).toBe('ko');

        fireEvent.click(screen.getByRole('button', { name: 'English' }));
        expect(screen.getByTestId('current-lang')).toHaveTextContent('en');
        expect(localStorage.getItem('language')).toBe('en');
        expect(i18n.language).toBe('en');
        expect(document.documentElement.lang).toBe('en');

        fireEvent.click(screen.getByRole('button', { name: 'Chinese' }));
        expect(screen.getByTestId('current-lang')).toHaveTextContent('zh');
        expect(localStorage.getItem('language')).toBe('zh');
        expect(i18n.language).toBe('zh');
        expect(document.documentElement.lang).toBe('zh');
    });
});
