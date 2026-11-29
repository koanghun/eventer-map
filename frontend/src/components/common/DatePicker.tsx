import React, { useState, useRef, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { addMonths, addWeeks, format, parseISO, isValid } from 'date-fns';
import { Calendar as CalendarIcon, X } from 'lucide-react';
import { DateRange, DayButton, DayEventHandler } from 'react-day-picker';

import { cn } from '../../lib/utils';
import { useWindowEvent } from '../../hooks/useWindowEvent';
import { Button } from '../ui/button';
import { Calendar, CalendarDayButton } from '../ui/calendar';
import { Popover, PopoverContent, PopoverTrigger } from '../ui/popover';
import { Label } from '../ui/label';

interface DatePickerProps {
    startDate: string;
    endDate: string;
    onDateChange: (start: string, end: string) => void;
    onClearDate?: () => void;
    allDatesLabel?: string;
    clearLabel?: string;
}

interface QuickPresetConfig {
    key: 'today' | 'oneWeek' | 'oneMonth';
    labelKey: string;
    defaultLabel: string;
    getEndDate: (baseDate: Date) => Date;
}

const QUICK_DATE_PRESETS: QuickPresetConfig[] = [
    {
        key: 'today',
        labelKey: 'datePicker.quickSearch.today',
        defaultLabel: 'Today',
        getEndDate: (baseDate) => baseDate,
    },
    {
        key: 'oneWeek',
        labelKey: 'datePicker.quickSearch.oneWeek',
        defaultLabel: '1 Week',
        getEndDate: (baseDate) => addWeeks(baseDate, 1),
    },
    {
        key: 'oneMonth',
        labelKey: 'datePicker.quickSearch.oneMonth',
        defaultLabel: '1 Month',
        getEndDate: (baseDate) => addMonths(baseDate, 1),
    },
];

function parseDate(dStr: string): Date | undefined {
    const d = parseISO(dStr);
    return isValid(d) ? d : undefined;
}

function DatePicker({ startDate, endDate, onDateChange, onClearDate, allDatesLabel, clearLabel }: DatePickerProps) {
    const { t } = useTranslation();
    const [dragRange, setDragRange] = useState<DateRange | null>(null);

    const dragRef = useRef<{
        isDragging: boolean;
        start: Date | null;
        end: Date | null;
    }>({
        isDragging: false,
        start: null,
        end: null,
    });

    const sDate = parseDate(startDate);
    const eDate = parseDate(endDate);
    const propRange: DateRange | undefined =
        sDate || eDate ? { from: sDate, to: eDate } : undefined;
    const range = dragRange ?? propRange;

    const commitDrag = () => {
        if (!dragRef.current.isDragging || !dragRef.current.start) return;

        const start = dragRef.current.start;
        const end = dragRef.current.end ?? start;
        dragRef.current = { isDragging: false, start: null, end: null };

        const from = start <= end ? start : end;
        const to = start <= end ? end : start;

        setDragRange(null);
        onDateChange(format(from, 'yyyy-MM-dd'), format(to, 'yyyy-MM-dd'));
    };

    useWindowEvent('mouseup', commitDrag);
    useWindowEvent('touchend', (e) => {
        if (!dragRef.current.isDragging) return;
        // 터치 후 합성되는 mouse 이벤트가 선택을 한 번 더 시작하지 않도록 차단
        e.preventDefault();
        commitDrag();
    });
    useWindowEvent('touchcancel', () => {
        dragRef.current = { isDragging: false, start: null, end: null };
        setDragRange(null);
    });

const handleDayMouseEnter: DayEventHandler<React.MouseEvent> = (date, modifiers) => {
    if (!dragRef.current.isDragging || !dragRef.current.start || modifiers.disabled) return;
    dragRef.current.end = date;
    const start = dragRef.current.start;
    const from = start <= date ? start : date;
    const to = start <= date ? date : start;
    setDragRange({ from, to });
};

const calendarComponents = useMemo(() => {
    const startDrag = (date: Date) => {
        dragRef.current = { isDragging: true, start: date, end: date };
        setDragRange({ from: date, to: date });
    };

    // 터치는 시작한 버튼에만 이벤트가 전달되므로 손가락 아래의 날짜를 좌표로 찾는다
    const extendDragToPoint = (x: number, y: number) => {
        const { isDragging, start } = dragRef.current;
        const iso = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-iso-date]')?.dataset.isoDate;
        if (!isDragging || !start || !iso) return;
        const date = parseISO(iso);
        dragRef.current.end = date;
        setDragRange(start <= date ? { from: start, to: date } : { from: date, to: start });
    };

    return {
        DayButton: (props: React.ComponentProps<typeof DayButton>) => (
            <CalendarDayButton
                {...props}
                className={cn(props.className, 'touch-none')}
                data-iso-date={props.modifiers.disabled ? undefined : format(props.day.date, 'yyyy-MM-dd')}
                onMouseDown={(e) => {
                    props.onMouseDown?.(e);
                    if (e.button !== 0 || props.modifiers.disabled) return;
                    e.preventDefault();
                    startDrag(props.day.date);
                }}
                onTouchStart={(e) => {
                    props.onTouchStart?.(e);
                    if (!props.modifiers.disabled) startDrag(props.day.date);
                }}
                onTouchMove={(e) => {
                    props.onTouchMove?.(e);
                    extendDragToPoint(e.touches[0].clientX, e.touches[0].clientY);
                }}
            />
        ),
    };
}, []);

const buttonText =
    range?.from && range?.to
        ? format(range.from, 'yyyy-MM-dd') === format(range.to, 'yyyy-MM-dd')
            ? format(range.from, 'yyyy-MM-dd')
            : `${format(range.from, 'yyyy-MM-dd')} - ${format(range.to, 'yyyy-MM-dd')}`
        : range?.from
            ? t('datePicker.fromDateOnward', {
                date: format(range.from, 'yyyy-MM-dd'),
                defaultValue: 'From {{date}}',
            })
            : onClearDate
                ? allDatesLabel || t('datePicker.allDates', 'All dates')
                : 'Select Date';

const now = new Date();
const todayStr = format(now, 'yyyy-MM-dd');

const handleQuickPresetClick = (preset: QuickPresetConfig) => {
    const current = new Date();
    const start = format(current, 'yyyy-MM-dd');
    const end = format(preset.getEndDate(current), 'yyyy-MM-dd');
    onDateChange(start, end);
};

return (
    <div className="flex flex-col gap-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
            <Label htmlFor="date" className="text-primary font-bold text-base">
                📅 {t('datePicker.label', 'Select Date')}
            </Label>
            {onClearDate && (startDate || endDate) && (
                <button
                    type="button"
                    onClick={onClearDate}
                    className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline shrink-0"
                >
                    <X className="w-3 h-3" />
                    {clearLabel || allDatesLabel || t('datePicker.allDates', 'All dates')}
                </button>
            )}
        </div>

        <Popover>
            <PopoverTrigger asChild>
                <Button
                    variant={"outline"}
                    className={cn(
                        "w-full min-w-0 justify-start text-left font-normal border-input bg-background shadow-sm hover:bg-accent hover:text-accent-foreground",
                        !startDate && "text-muted-foreground"
                    )}
                >
                    <CalendarIcon className="mr-2 h-4 w-4 shrink-0" />
                    <span className="truncate">{buttonText}</span>
                </Button>
            </PopoverTrigger>
            <PopoverContent className="w-auto p-0 bg-card border-border" align="start">
                <Calendar
                    mode="range"
                    defaultMonth={sDate}
                    selected={range}
                    onSelect={() => { }}
                    onDayMouseEnter={handleDayMouseEnter}
                    components={calendarComponents}
                />
            </PopoverContent>
        </Popover>

        <div
            className="flex flex-wrap gap-1.5"
            role="group"
            aria-label={t('datePicker.quickSearch.groupLabel', 'Quick date selection')}
        >
            {QUICK_DATE_PRESETS.map((preset) => {
                const presetEndStr = format(preset.getEndDate(now), 'yyyy-MM-dd');
                const isActive = startDate === todayStr && endDate === presetEndStr;

                return (
                    <Button
                        key={preset.key}
                        type="button"
                        variant="outline"
                        size="sm"
                        aria-pressed={isActive}
                        onClick={() => handleQuickPresetClick(preset)}
                        className={cn(
                            'flex-1 min-w-fit h-7 px-2 text-xs font-medium transition-colors',
                            isActive
                                ? 'bg-primary/15 border-primary/60 text-primary font-semibold hover:bg-primary/20 hover:text-primary'
                                : 'bg-background text-muted-foreground hover:text-foreground'
                        )}
                    >
                        {t(preset.labelKey, preset.defaultLabel)}
                    </Button>
                );
            })}
        </div>
    </div>
);
    }

export default DatePicker;
