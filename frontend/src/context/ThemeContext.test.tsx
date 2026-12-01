import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { ThemeProvider, useTheme } from './ThemeContext';

function ThemeConsumer() {
    const { theme, toggleTheme } = useTheme();
    return (
        <div>
            <span data-testid="current-theme">{theme}</span>
            <button type="button" onClick={toggleTheme}>
                toggle-theme
            </button>
        </div>
    );
}

describe('ThemeContext', () => {
    beforeEach(() => {
        localStorage.clear();
        document.documentElement.removeAttribute('data-theme');
    });

    it('loads light/dark from localStorage and falls back to dark on invalid values or storage errors', () => {
        localStorage.setItem('theme', 'light');
        const { unmount: unmountLight } = render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );
        expect(screen.getByTestId('current-theme')).toHaveTextContent('light');
        unmountLight();

        localStorage.setItem('theme', 'dark');
        const { unmount: unmountDark } = render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );
        expect(screen.getByTestId('current-theme')).toHaveTextContent('dark');
        unmountDark();

        localStorage.setItem('theme', 'sepia');
        const { unmount: unmountInvalid } = render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );
        expect(screen.getByTestId('current-theme')).toHaveTextContent('dark');
        unmountInvalid();

        const getItemSpy = jest.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
            throw new Error('storage blocked');
        });
        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );
        expect(screen.getByTestId('current-theme')).toHaveTextContent('dark');
        getItemSpy.mockRestore();
    });

    it('applies data-theme on documentElement on initial mount without writing to localStorage', () => {
        const setItemSpy = jest.spyOn(Storage.prototype, 'setItem');

        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );

        expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
        expect(setItemSpy).not.toHaveBeenCalled();
        setItemSpy.mockRestore();
    });

    it('updates state, data-theme attribute, and localStorage when toggleTheme is called', () => {
        localStorage.setItem('theme', 'dark');
        const setItemSpy = jest.spyOn(Storage.prototype, 'setItem');

        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );

        fireEvent.click(screen.getByRole('button', { name: 'toggle-theme' }));
        expect(screen.getByTestId('current-theme')).toHaveTextContent('light');
        expect(document.documentElement.getAttribute('data-theme')).toBe('light');
        expect(setItemSpy).toHaveBeenCalledWith('theme', 'light');

        fireEvent.click(screen.getByRole('button', { name: 'toggle-theme' }));
        expect(screen.getByTestId('current-theme')).toHaveTextContent('dark');
        expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
        expect(setItemSpy).toHaveBeenCalledWith('theme', 'dark');
        setItemSpy.mockRestore();
    });

    it('keeps Tailwind dark: variants keyed to the data-theme attribute the provider sets', () => {
        // eslint-disable-next-line @typescript-eslint/no-var-requires
        const tailwindConfig = require('../../tailwind.config.js');
        expect(tailwindConfig.darkMode).toEqual(['selector', '[data-theme="dark"]']);
    });
});
