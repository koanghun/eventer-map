import { fireEvent, render, screen } from '@testing-library/react';
import GuideDialog from './GuideDialog';

jest.mock('react-router-dom', () => ({
    Link: ({ to, children, ...rest }: { to: string; children: React.ReactNode }) => {
        const React = require('react');
        return React.createElement('a', { href: to, ...rest }, children);
    },
}));

jest.mock('react-i18next', () => ({
    useTranslation: () => ({ t: (key: string) => key }),
}));

describe('GuideDialog', () => {
    it('renders every guide section with only the first one expanded', () => {
        render(<GuideDialog open onOpenChange={() => {}} />);

        screen.getByText('guide.title');
        for (const key of ['basics', 'register', 'credit', 'modRequest', 'personal', 'points', 'rules']) {
            screen.getByText(`guide.sections.${key}.title`);
        }
        screen.getByText('guide.sections.credit.item4');

        const sections = screen.getAllByRole('group') as HTMLDetailsElement[];
        expect(sections.map((section) => section.open)).toEqual([true, false, false, false, false, false, false]);
    });

    it('closes when the privacy link navigates away', () => {
        const onOpenChange = jest.fn();
        render(<GuideDialog open onOpenChange={onOpenChange} />);

        fireEvent.click(screen.getByRole('link', { name: 'footer.privacy' }));
        expect(onOpenChange).toHaveBeenCalledWith(false);
    });

    it('closes via the close button', () => {
        const onOpenChange = jest.fn();
        render(<GuideDialog open onOpenChange={onOpenChange} />);

        fireEvent.click(screen.getByRole('button', { name: 'Close' }));
        expect(onOpenChange).toHaveBeenCalledWith(false);
    });
});
