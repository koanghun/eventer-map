import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import UserAvatar from './UserAvatar';

const image = () => screen.queryByRole('img', { hidden: true });

describe('UserAvatar', () => {
    it('shows the image when a safe URL is given', () => {
        render(<UserAvatar name="alice" imageUrl="https://cdn.example.com/users/profiles/a.jpg" />);
        expect(image()).toHaveAttribute('src', 'https://cdn.example.com/users/profiles/a.jpg');
    });

    it('falls back to the initial without an image, for unsafe URLs, and when loading fails', () => {
        const { rerender } = render(<UserAvatar name="alice" />);
        expect(screen.getByText('A')).toBeInTheDocument();

        rerender(<UserAvatar name="bob" imageUrl="data:text/html,x" />);
        expect(image()).toBeNull();
        expect(screen.getByText('B')).toBeInTheDocument();

        rerender(<UserAvatar name="carol" imageUrl="https://cdn.example.com/users/profiles/c.jpg" />);
        fireEvent.error(image()!);
        expect(image()).toBeNull();
        expect(screen.getByText('C')).toBeInTheDocument();
    });

    it('uses a placeholder for deleted users', () => {
        render(<UserAvatar />);
        expect(screen.getByText('?')).toBeInTheDocument();
    });

    it('decorates only the mascot bot', () => {
        const { rerender } = render(<UserAvatar name="alice" />);
        expect(screen.queryByTestId('bot-avatar')).not.toBeInTheDocument();

        rerender(<UserAvatar name="イベマちゃん" isBot />);
        expect(screen.getByTestId('bot-avatar')).toHaveTextContent('イ');
    });
});
