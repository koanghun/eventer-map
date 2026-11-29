import { useTranslation } from 'react-i18next';
import { ShieldCheck } from 'lucide-react';
import { cn } from '../../lib/utils';
import { levelTier, levelTierClassName } from '../../lib/userLevel';

interface LevelBadgeProps {
    level: number;
    /** 관리자는 레벨 대신 관리자 배지를 표시합니다. */
    isAdmin?: boolean;
    className?: string;
}

const badgeBaseClassName =
    'inline-flex items-center shrink-0 rounded-full border px-1.5 py-px text-[10px] font-bold leading-tight';

export default function LevelBadge({ level, isAdmin = false, className }: LevelBadgeProps) {
    const { t } = useTranslation();

    if (isAdmin) {
        return (
            <span
                data-tier="admin"
                className={cn(badgeBaseClassName, 'gap-0.5 bg-primary text-primary-foreground border-primary', className)}
            >
                <ShieldCheck className="h-2.5 w-2.5" aria-hidden="true" />
                {t('points.adminBadge', 'Admin')}
            </span>
        );
    }

    const tier = levelTier(level);
    return (
        <span
            data-tier={tier}
            title={t('points.levelTitle', { level })}
            className={cn(badgeBaseClassName, 'tabular-nums', levelTierClassName[tier], className)}
        >
            {t('points.levelShort', { level })}
        </span>
    );
}
