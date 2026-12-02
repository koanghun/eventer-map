import { render, screen, fireEvent } from '@testing-library/react';
import '@testing-library/jest-dom';
import { I18nextProvider } from 'react-i18next';
import i18n from '../../i18n/config';
import DatePicker from './DatePicker';

jest.mock('../ui/calendar', () => ({
    Calendar: ({
        selected,
        onDayMouseEnter,
        components,
    }: {
        selected?: { from?: Date; to?: Date };
        onDayMouseEnter?: (date: Date, modifiers: Record<string, boolean>, e: React.MouseEvent) => void;
        components?: { DayButton?: React.ComponentType<any> };
    }) => {
        const DayBtn = components?.DayButton;
        const day12 = new Date(2026, 10, 12);
        const day14 = new Date(2026, 10, 14);
        return (
            <div
                data-testid="mock-calendar"
                data-selected-from={selected?.from ? selected.from.toISOString() : ''}
                data-selected-to={selected?.to ? selected.to.toISOString() : ''}
            >
                {DayBtn && (
                    <>
                        <DayBtn
                            data-testid="day-12"
                            day={{ date: day12 }}
                            modifiers={{}}
                            onMouseEnter={(e: React.MouseEvent) => onDayMouseEnter?.(day12, {}, e)}
                        >
                            12
                        </DayBtn>
                        <DayBtn
                            data-testid="day-14"
                            day={{ date: day14 }}
                            modifiers={{}}
                            onMouseEnter={(e: React.MouseEvent) => onDayMouseEnter?.(day14, {}, e)}
                        >
                            14
                        </DayBtn>
                    </>
                )}
            </div>
        );
    },
    CalendarDayButton: ({ day: _day, modifiers: _modifiers, ...props }: any) => <button {...props} />,
}));

describe('DatePicker quick search buttons', () => {
    beforeEach(async () => {
        jest.useFakeTimers();
        jest.setSystemTime(new Date(2026, 10, 12, 11, 0, 0));
        await i18n.changeLanguage('ko');
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    const renderDatePicker = (props?: Partial<React.ComponentProps<typeof DatePicker>>) => {
        const onDateChange = jest.fn();
        const utils = render(
            <I18nextProvider i18n={i18n}>
                <DatePicker
                    startDate="2026-11-12"
                    endDate="2026-11-12"
                    onDateChange={onDateChange}
                    {...props}
                />
            </I18nextProvider>
        );
        return { onDateChange, ...utils };
    };

    it('renders today, one week, and one month quick search buttons', () => {
        renderDatePicker();

        expect(screen.getByRole('button', { name: '오늘' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: '일주일 후' })).toBeInTheDocument();
        expect(screen.getByRole('button', { name: '한달 후' })).toBeInTheDocument();
    });

    it('selects today range when clicking 오늘', () => {
        const { onDateChange } = renderDatePicker({
            startDate: '2026-11-01',
            endDate: '2026-11-05',
        });

        fireEvent.click(screen.getByRole('button', { name: '오늘' }));
        expect(onDateChange).toHaveBeenCalledWith('2026-11-12', '2026-11-12');
    });

    it('selects today through one week later when clicking 일주일 후', () => {
        const { onDateChange } = renderDatePicker();

        fireEvent.click(screen.getByRole('button', { name: '일주일 후' }));
        expect(onDateChange).toHaveBeenCalledWith('2026-11-12', '2026-11-19');
    });

    it('selects today through one month later when clicking 한달 후', () => {
        const { onDateChange } = renderDatePicker();

        fireEvent.click(screen.getByRole('button', { name: '한달 후' }));
        expect(onDateChange).toHaveBeenCalledWith('2026-11-12', '2026-12-12');
    });

    it('marks matching quick search button as pressed', () => {
        renderDatePicker({
            startDate: '2026-11-12',
            endDate: '2026-11-19',
        });

        expect(screen.getByRole('button', { name: '오늘' })).toHaveAttribute('aria-pressed', 'false');
        expect(screen.getByRole('button', { name: '일주일 후' })).toHaveAttribute('aria-pressed', 'true');
        expect(screen.getByRole('button', { name: '한달 후' })).toHaveAttribute('aria-pressed', 'false');
    });

    it('renders open-ended onward label when endDate is empty and triggers clearLabel callback', () => {
        const onClearDate = jest.fn();
        renderDatePicker({
            startDate: '2026-11-12',
            endDate: '',
            onClearDate,
            clearLabel: '이후 전체',
        });

        expect(screen.getByRole('button', { name: /2026-11-12 이후/ })).toBeInTheDocument();
        const resetBtn = screen.getByRole('button', { name: '이후 전체' });
        expect(resetBtn).toBeInTheDocument();
        fireEvent.click(resetBtn);
        expect(onClearDate).toHaveBeenCalledTimes(1);
    });

    it('derives displayed range directly from startDate/endDate props across rerenders', () => {
        const { onDateChange, rerender } = renderDatePicker({
            startDate: '2026-11-12',
            endDate: '2026-11-12',
        });

        expect(screen.getByRole('button', { name: '2026-11-12' })).toBeInTheDocument();

        rerender(
            <I18nextProvider i18n={i18n}>
                <DatePicker
                    startDate="2026-11-15"
                    endDate="2026-11-20"
                    onDateChange={onDateChange}
                />
            </I18nextProvider>
        );

        expect(screen.getByRole('button', { name: '2026-11-15 - 2026-11-20' })).toBeInTheDocument();
    });

    it('previews dragged range and commits formatted dates on window mouseup', () => {
        const { onDateChange } = renderDatePicker({
            startDate: '2026-11-12',
            endDate: '2026-11-12',
        });

        fireEvent.click(screen.getByRole('button', { name: '2026-11-12' }));
        fireEvent.mouseDown(screen.getByTestId('day-12'), { button: 0 });
        fireEvent.mouseEnter(screen.getByTestId('day-14'));

        expect(screen.getByRole('button', { name: '2026-11-12 - 2026-11-14' })).toBeInTheDocument();

        fireEvent.mouseUp(window);
        expect(onDateChange).toHaveBeenCalledWith('2026-11-12', '2026-11-14');
    });

    it('extends the range by touch drag and commits once on touchend', () => {
        const { onDateChange } = renderDatePicker();

        fireEvent.click(screen.getByRole('button', { name: '2026-11-12' }));
        const day14 = screen.getByTestId('day-14');
        // jsdom does not implement layout hit testing
        document.elementFromPoint = jest.fn(() => day14);

        fireEvent.touchStart(screen.getByTestId('day-12'));
        fireEvent.touchMove(screen.getByTestId('day-12'), { touches: [{ clientX: 1, clientY: 1 }] });
        // fireEvent returns false when preventDefault() suppressed the synthetic mouse events
        expect(fireEvent.touchEnd(window)).toBe(false);

        expect(onDateChange).toHaveBeenCalledTimes(1);
        expect(onDateChange).toHaveBeenCalledWith('2026-11-12', '2026-11-14');
    });
    it('selects whole months by dragging in month mode', () => {
        const { onDateChange } = renderDatePicker();

        fireEvent.click(screen.getByRole('button', { name: '2026-11-12' }));
        fireEvent.click(screen.getByRole('button', { name: '월' }));
        expect(screen.getByText('2026')).toBeInTheDocument();

        fireEvent.mouseDown(screen.getByRole('button', { name: '11월' }), { button: 0 });
        fireEvent.mouseEnter(screen.getByRole('button', { name: '9월' }));
        expect(screen.getByRole('button', { name: '2026-09 - 2026-11' })).toBeInTheDocument();

        fireEvent.mouseUp(window);
        expect(onDateChange).toHaveBeenCalledWith('2026-09-01', '2026-11-30');
    });

    it('selects a single month on click and navigates years', () => {
        const { onDateChange } = renderDatePicker();

        fireEvent.click(screen.getByRole('button', { name: '2026-11-12' }));
        fireEvent.click(screen.getByRole('button', { name: '월' }));
        fireEvent.click(screen.getByRole('button', { name: '다음 연도' }));
        expect(screen.getByText('2027')).toBeInTheDocument();

        fireEvent.mouseDown(screen.getByRole('button', { name: '2월' }), { button: 0 });
        fireEvent.mouseUp(window);
        expect(onDateChange).toHaveBeenCalledWith('2027-02-01', '2027-02-28');
    });

    it('shows whole-month ranges in yyyy-MM format', () => {
        renderDatePicker({ startDate: '2026-12-01', endDate: '2026-12-31' });

        expect(screen.getByRole('button', { name: '2026-12' })).toBeInTheDocument();
    });
});
