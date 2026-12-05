import { useTranslation } from 'react-i18next';
import { EventCategory } from '../../api/generated/model';
import { cn } from '../../lib/utils';

interface EventCategoryBadgeProps {
    category?: EventCategory;
    className?: string;
}

/** 이벤트 카테고리 라벨. 미분류(OTHER)는 표시하지 않습니다. */
export default function EventCategoryBadge({ category, className }: EventCategoryBadgeProps) {
    const { t } = useTranslation();
    if (!category || category === EventCategory.OTHER) return null;
    return (
        <span
            className={cn(
                'inline-flex items-center rounded-full bg-primary/10 px-2 py-0.5 text-[10px] font-semibold text-primary whitespace-nowrap',
                className
            )}
        >
            {t(`event.categories.${category}`, category)}
        </span>
    );
}
