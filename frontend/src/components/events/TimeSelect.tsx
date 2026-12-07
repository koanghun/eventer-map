import { cn } from '../../lib/utils';

const MINUTE_STEP = 10;

const TIME_OPTIONS = Array.from({ length: (24 * 60) / MINUTE_STEP }, (_, i) => {
    const minutes = i * MINUTE_STEP;
    return `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;
});

interface TimeSelectProps {
    id: string;
    value: string;
    onChange: (value: string) => void;
    disabled?: boolean;
    className?: string;
}

export function TimeSelect({ id, value, onChange, disabled, className }: TimeSelectProps) {
    // Keep a legacy off-step value (e.g. 18:15) selectable so editing doesn't silently drop it.
    const options = value && !TIME_OPTIONS.includes(value) ? [...TIME_OPTIONS, value].sort() : TIME_OPTIONS;

    return (
        <select
            id={id}
            value={value}
            onChange={(e) => onChange(e.target.value)}
            disabled={disabled}
            className={cn(
                'flex w-full min-w-0 rounded-md border border-input bg-background ring-offset-background focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer',
                className
            )}
        >
            <option value="">--:--</option>
            {options.map((time) => (
                <option key={time} value={time}>
                    {time}
                </option>
            ))}
        </select>
    );
}
