import { useTranslation } from 'react-i18next';
import { ShieldCheck, Sparkles } from 'lucide-react';
import { cn } from '../../lib/utils';
import { levelTier, levelTierClassName } from '../../lib/userLevel';

interface LevelBadgeProps {
    level: number;
    /** 관리자는 레벨 대신 관리자 배지를 표시합니다. */
    isAdmin?: boolean;
    /** AI 마스코트 봇은 레벨 대신 AI 배지를 표시합니다. */
    isBot?: boolean;
    className?: string;
}

const badgeBaseClassName =
    'inline-flex items-center shrink-0 rounded-full border px-1.5 py-px text-[10px] font-bold leading-tight';

export default function LevelBadge({ level, isAdmin = false, isBot = false, className }: LevelBadgeProps) {
    const { t } = useTranslation();

    if (isBot) {
        return (
            <span
                data-tier="bot"
                title={t('points.botBadgeTitle', 'AI mascot account')}
                className={cn(badgeBaseClassName, 'gap-0.5 border-pink-300 bg-gradient-to-r from-pink-100 to-orange-100 text-pink-700 dark:border-pink-400/50 dark:from-pink-500/25 dark:to-orange-500/25 dark:text-pink-200', className)}
            >
                <Sparkles className="h-2.5 w-2.5" aria-hidden="true" />
                {t('points.botBadge', 'AI')}
            </span>
        );
    }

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
