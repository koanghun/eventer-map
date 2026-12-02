import React, { useState, useRef, useMemo, useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import {
    addMonths,
    addWeeks,
    endOfMonth,
    format,
    isSameDay,
    isValid,
    parseISO,
    startOfMonth,
} from 'date-fns';
import { Calendar as CalendarIcon, ChevronLeftIcon, ChevronRightIcon, X } from 'lucide-react';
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

type SelectionUnit = 'day' | 'month';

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

const SELECTION_UNITS: { unit: SelectionUnit; labelKey: string; defaultLabel: string }[] = [
    { unit: 'day', labelKey: 'datePicker.unit.day', defaultLabel: 'Day' },
    { unit: 'month', labelKey: 'datePicker.unit.month', defaultLabel: 'Month' },
];

function parseDate(dStr: string): Date | undefined {
    const d = parseISO(dStr);
    return isValid(d) ? d : undefined;
}

function toRange(a: Date, b: Date, unit: SelectionUnit): { from: Date; to: Date } {
    const from = a <= b ? a : b;
    const to = a <= b ? b : a;
    return unit === 'month' ? { from: startOfMonth(from), to: endOfMonth(to) } : { from, to };
}

function isWholeMonthRange(from: Date, to: Date): boolean {
    return isSameDay(from, startOfMonth(from)) && isSameDay(to, endOfMonth(to));
}

function formatRange(from: Date, to: Date): string {
    const pattern = isWholeMonthRange(from, to) ? 'yyyy-MM' : 'yyyy-MM-dd';
    const fromStr = format(from, pattern);
    const toStr = format(to, pattern);
    return fromStr === toStr ? fromStr : `${fromStr} - ${toStr}`;
}

interface MonthGridProps {
    year: number;
    onYearChange: (year: number) => void;
    range: DateRange | undefined;
    locale: string;
    onMonthDragStart: (month: Date) => void;
    onMonthDragEnter: (month: Date) => void;
    onTouchDragMove: (x: number, y: number) => void;
    previousYearLabel: string;
    nextYearLabel: string;
}

// Defined at module level so the grid is not remounted mid-drag (see CalendarRoot).
function MonthGrid({
    year,
    onYearChange,
    range,
    locale,
    onMonthDragStart,
    onMonthDragEnter,
    onTouchDragMove,
    previousYearLabel,
    nextYearLabel,
}: MonthGridProps) {
    const rangeFrom = range?.from ? startOfMonth(range.from) : undefined;
    const rangeTo = range?.to ? startOfMonth(range.to) : rangeFrom;

    return (
        <div className="p-3 w-[16.5rem]">
            <div className="flex items-center justify-between mb-3">
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="h-8 w-8"
                    aria-label={previousYearLabel}
                    onClick={() => onYearChange(year - 1)}
                >
                    <ChevronLeftIcon className="h-4 w-4" />
                </Button>
                <span className="text-sm font-medium select-none">{year}</span>
                <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="h-8 w-8"
                    aria-label={nextYearLabel}
                    onClick={() => onYearChange(year + 1)}
                >
                    <ChevronRightIcon className="h-4 w-4" />
                </Button>
            </div>
            <div className="grid grid-cols-3 gap-1">
                {Array.from({ length: 12 }, (_, i) => {
                    const month = new Date(year, i, 1);
                    const isStart = !!rangeFrom && month.getTime() === rangeFrom.getTime();
                    const isEnd = !!rangeTo && month.getTime() === rangeTo.getTime();
                    const isInRange = !!rangeFrom && !!rangeTo && month >= rangeFrom && month <= rangeTo;
                    return (
                        <button
                            key={i}
                            type="button"
                            data-iso-date={format(month, 'yyyy-MM-dd')}
                            aria-pressed={isInRange}
                            className={cn(
                                'h-9 rounded-md text-sm select-none touch-none transition-colors',
                                isStart || isEnd
                                    ? 'bg-primary text-primary-foreground'
                                    : isInRange
                                        ? 'bg-accent text-accent-foreground'
                                        : 'hover:bg-accent hover:text-accent-foreground'
                            )}
                            onMouseDown={(e) => {
                                if (e.button !== 0) return;
                                e.preventDefault();
                                onMonthDragStart(month);
                            }}
                            onMouseEnter={() => onMonthDragEnter(month)}
                            onTouchStart={() => onMonthDragStart(month)}
                            onTouchMove={(e) => onTouchDragMove(e.touches[0].clientX, e.touches[0].clientY)}
                        >
                            {month.toLocaleString(locale, { month: 'short' })}
                        </button>
                    );
                })}
            </div>
        </div>
    );
}

function DatePicker({ startDate, endDate, onDateChange, onClearDate, allDatesLabel, clearLabel }: DatePickerProps) {
    const { t, i18n } = useTranslation();
    const [dragRange, setDragRange] = useState<DateRange | null>(null);
    const [unit, setUnit] = useState<SelectionUnit>('day');

    const sDate = parseDate(startDate);
    const eDate = parseDate(endDate);
    const [viewYear, setViewYear] = useState(() => (sDate ?? new Date()).getFullYear());

    const dragRef = useRef<{
        isDragging: boolean;
        unit: SelectionUnit;
        start: Date | null;
        end: Date | null;
    }>({
        isDragging: false,
        unit: 'day',
        start: null,
        end: null,
    });

    const propRange: DateRange | undefined =
        sDate || eDate ? { from: sDate, to: eDate } : undefined;
    const range = dragRange ?? propRange;

    const resetDrag = () => {
        dragRef.current = { isDragging: false, unit: dragRef.current.unit, start: null, end: null };
    };

    const commitDrag = () => {
        const { isDragging, start, end, unit: dragUnit } = dragRef.current;
        if (!isDragging || !start) return;
        resetDrag();

        const { from, to } = toRange(start, end ?? start, dragUnit);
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
        resetDrag();
        setDragRange(null);
    });

    const startDrag = useCallback((date: Date, dragUnit: SelectionUnit) => {
        dragRef.current = { isDragging: true, unit: dragUnit, start: date, end: date };
        setDragRange(toRange(date, date, dragUnit));
    }, []);

    const extendDrag = useCallback((date: Date) => {
        const { isDragging, start, unit: dragUnit } = dragRef.current;
        if (!isDragging || !start) return;
        dragRef.current.end = date;
        setDragRange(toRange(start, date, dragUnit));
    }, []);

    // 터치는 시작한 버튼에만 이벤트가 전달되므로 손가락 아래의 날짜를 좌표로 찾는다
    const extendDragToPoint = useCallback((x: number, y: number) => {
        const iso = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-iso-date]')?.dataset.isoDate;
        if (iso) extendDrag(parseISO(iso));
    }, [extendDrag]);

    const handleDayMouseEnter: DayEventHandler<React.MouseEvent> = (date, modifiers) => {
        if (!modifiers.disabled) extendDrag(date);
    };

    const calendarComponents = useMemo(() => ({
        DayButton: (props: React.ComponentProps<typeof DayButton>) => (
            <CalendarDayButton
                {...props}
                className={cn(props.className, 'touch-none')}
                data-iso-date={props.modifiers.disabled ? undefined : format(props.day.date, 'yyyy-MM-dd')}
                onMouseDown={(e) => {
                    props.onMouseDown?.(e);
                    if (e.button !== 0 || props.modifiers.disabled) return;
                    e.preventDefault();
                    startDrag(props.day.date, 'day');
                }}
                onTouchStart={(e) => {
                    props.onTouchStart?.(e);
                    if (!props.modifiers.disabled) startDrag(props.day.date, 'day');
                }}
                onTouchMove={(e) => {
                    props.onTouchMove?.(e);
                    extendDragToPoint(e.touches[0].clientX, e.touches[0].clientY);
                }}
            />
        ),
    }), [startDrag, extendDragToPoint]);

    const handleMonthDragStart = useCallback((month: Date) => startDrag(month, 'month'), [startDrag]);

    const handleUnitChange = (next: SelectionUnit) => {
        if (next === 'month') setViewYear((sDate ?? new Date()).getFullYear());
        setUnit(next);
    };

    const buttonText =
        range?.from && range?.to
            ? formatRange(range.from, range.to)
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
                    <div
                        className="flex gap-1 px-3 pt-3"
                        role="group"
                        aria-label={t('datePicker.unit.groupLabel', 'Selection unit')}
                    >
                        {SELECTION_UNITS.map((option) => (
                            <Button
                                key={option.unit}
                                type="button"
                                variant="outline"
                                size="sm"
                                aria-pressed={unit === option.unit}
                                onClick={() => handleUnitChange(option.unit)}
                                className={cn(
                                    'flex-1 h-7 text-xs font-medium',
                                    unit === option.unit
                                        ? 'bg-primary/15 border-primary/60 text-primary font-semibold hover:bg-primary/20 hover:text-primary'
                                        : 'bg-background text-muted-foreground hover:text-foreground'
                                )}
                            >
                                {t(option.labelKey, option.defaultLabel)}
                            </Button>
                        ))}
                    </div>
                    {unit === 'day' ? (
                        <Calendar
                            mode="range"
                            defaultMonth={sDate}
                            selected={range}
                            onSelect={() => { }}
                            onDayMouseEnter={handleDayMouseEnter}
                            components={calendarComponents}
                        />
                    ) : (
                        <MonthGrid
                            year={viewYear}
                            onYearChange={setViewYear}
                            range={range}
                            locale={i18n.language}
                            onMonthDragStart={handleMonthDragStart}
                            onMonthDragEnter={extendDrag}
                            onTouchDragMove={extendDragToPoint}
                            previousYearLabel={t('datePicker.monthPicker.previousYear', 'Previous year')}
                            nextYearLabel={t('datePicker.monthPicker.nextYear', 'Next year')}
                        />
                    )}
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
