import { useTranslation } from 'react-i18next';
import { EventCategory } from '../../api/generated/model';
import { EVENT_CATEGORIES } from '../../lib/eventCategory';
import { cn } from '../../lib/utils';

interface CategoryFilterProps {
    selected: EventCategory[];
    onChange: (next: EventCategory[]) => void;
}

const chipClass = (active: boolean) =>
    cn(
        'rounded-full border px-2.5 py-1 text-[11px] font-medium transition-colors',
        active
            ? 'border-primary bg-primary text-primary-foreground'
            : 'border-border bg-background text-muted-foreground hover:border-primary/50 hover:text-foreground'
    );

export default function CategoryFilter({ selected, onChange }: CategoryFilterProps) {
    const { t } = useTranslation();
    const toggle = (category: EventCategory) =>
        onChange(selected.includes(category) ? selected.filter((c) => c !== category) : [...selected, category]);

    return (
        <div role="group" aria-label={t('filter.category.label', 'Category')} className="flex flex-wrap gap-1.5">
            <button type="button" aria-pressed={selected.length === 0} className={chipClass(selected.length === 0)} onClick={() => onChange([])}>
                {t('filter.category.all', 'All')}
            </button>
            {EVENT_CATEGORIES.map((category) => (
                <button
                    key={category}
                    type="button"
                    aria-pressed={selected.includes(category)}
                    className={chipClass(selected.includes(category))}
                    onClick={() => toggle(category)}
                >
                    {t(`event.categories.${category}`, category)}
                </button>
            ))}
        </div>
    );
}
