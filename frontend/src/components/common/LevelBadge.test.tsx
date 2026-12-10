import { render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import LevelBadge from './LevelBadge';

jest.mock('react-i18next', () => ({
    useTranslation: () => ({
        t: (key: string, opts?: Record<string, unknown> | string) => {
            if (key === 'points.levelShort' && typeof opts === 'object') return `Lv.${opts.level}`;
            if (key === 'points.adminBadge') return 'Admin';
            if (key === 'points.botBadge') return 'AI';
            return key;
        },
    }),
}));

describe('LevelBadge', () => {
    it('shows the level with its tier color for regular users', () => {
        render(<LevelBadge level={12} />);
        const badge = screen.getByText('Lv.12');
        expect(badge).toHaveAttribute('data-tier', 'blue');
    });

    it('shows the admin badge instead of the level for admins', () => {
        render(<LevelBadge level={12} isAdmin />);
        expect(screen.queryByText('Lv.12')).not.toBeInTheDocument();
        expect(screen.getByText('Admin')).toHaveAttribute('data-tier', 'admin');
    });

    it('shows the AI badge instead of the level for the mascot bot', () => {
        render(<LevelBadge level={3} isBot />);
        expect(screen.queryByText('Lv.3')).not.toBeInTheDocument();
        expect(screen.getByText('AI')).toHaveAttribute('data-tier', 'bot');
    });
});
