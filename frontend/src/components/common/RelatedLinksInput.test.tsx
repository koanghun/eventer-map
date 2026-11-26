import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import { RelatedLinksInput } from './RelatedLinksInput';

describe('RelatedLinksInput', () => {
    beforeEach(async () => {
        await i18n.changeLanguage('ko');
    });

    const renderInput = (props: React.ComponentProps<typeof RelatedLinksInput>) =>
        render(
            <I18nextProvider i18n={i18n}>
                <RelatedLinksInput {...props} />
            </I18nextProvider>
        );

    it('renders label, inputs, provider badge, and adds/updates links', () => {
        const onChange = jest.fn();
        renderInput({
            label: '관련 링크',
            links: ['https://t.pia.jp/pia/event.do'],
            onChange,
        });

        expect(screen.getByText('관련 링크')).toBeInTheDocument();
        expect(screen.getByText('チケットぴあ')).toBeInTheDocument();

        const input = screen.getByPlaceholderText('https://...');
        fireEvent.change(input, { target: { value: 'https://eplus.jp/sf/detail/1' } });
        expect(onChange).toHaveBeenCalledWith(['https://eplus.jp/sf/detail/1']);

        // Only 1 link -> no remove button rendered, only add link button
        expect(screen.getAllByRole('button')).toHaveLength(1);

        fireEvent.click(screen.getByRole('button', { name: /링크 추가/ }));
        expect(onChange).toHaveBeenCalledWith(['https://t.pia.jp/pia/event.do', '']);
    });

    it('allows removing links when multiple entries exist', () => {
        const onChange = jest.fn();
        renderInput({
            label: '관련 링크 (선택)',
            links: ['https://example.com/1', 'https://example.com/2'],
            onChange,
        });

        const buttons = screen.getAllByRole('button');
        // Two remove buttons + one add button
        expect(buttons).toHaveLength(3);

        fireEvent.click(buttons[0]);
        expect(onChange).toHaveBeenCalledWith(['https://example.com/2']);
    });
});
