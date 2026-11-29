import { createContext, useContext, useState, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { getInitialLanguage, saveLanguage, type Language } from '../i18n/config';
import { useDocumentElementAttribute } from '../hooks/useDocumentElementAttribute';

interface LanguageContextType {
    language: Language;
    changeLanguage: (lang: Language) => void;
}

const LanguageContext = createContext<LanguageContextType | undefined>(undefined);

interface LanguageProviderProps {
    children: ReactNode;
}

export function LanguageProvider({ children }: LanguageProviderProps) {
    const { i18n } = useTranslation();
    const [language, setLanguage] = useState<Language>(() => getInitialLanguage());

    useDocumentElementAttribute('lang', language);

    const changeLanguage = (lang: Language) => {
        setLanguage(lang);
        saveLanguage(lang);
        void i18n.changeLanguage(lang);
    };

    return (
        <LanguageContext.Provider value={{ language, changeLanguage }}>
            {children}
        </LanguageContext.Provider>
    );
}

export function useLanguage() {
    const context = useContext(LanguageContext);
    if (context === undefined) {
        throw new Error('useLanguage must be used within a LanguageProvider');
    }
    return context;
}
