import React, { createContext, useContext, useState } from 'react';
import { useDocumentElementAttribute } from '../hooks/useDocumentElementAttribute';

type Theme = 'light' | 'dark';

interface ThemeContextType {
    theme: Theme;
    toggleTheme: () => void;
}

const ThemeContext = createContext<ThemeContextType | undefined>(undefined);

interface ThemeProviderProps {
    children: React.ReactNode;
}

function getInitialTheme(): Theme {
    try {
        const savedTheme = localStorage.getItem('theme');
        return savedTheme === 'light' || savedTheme === 'dark' ? savedTheme : 'dark';
    } catch {
        return 'dark';
    }
}

function saveTheme(theme: Theme): void {
    try {
        localStorage.setItem('theme', theme);
    } catch {
        // Ignore storage errors (e.g. private browsing / quota exceeded)
    }
}

export function ThemeProvider({ children }: ThemeProviderProps) {
    const [theme, setTheme] = useState<Theme>(getInitialTheme);

    useDocumentElementAttribute('data-theme', theme);

    const toggleTheme = () => {
        const next: Theme = theme === 'light' ? 'dark' : 'light';
        setTheme(next);
        saveTheme(next);
    };

    return (
        <ThemeContext.Provider value={{ theme, toggleTheme }}>
            {children}
        </ThemeContext.Provider>
    );
}

export const useTheme = () => {
    const context = useContext(ThemeContext);
    if (context === undefined) {
        throw new Error('useTheme must be used within a ThemeProvider');
    }
    return context;
};
