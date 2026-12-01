import { useTranslation } from 'react-i18next';
import { Bookmark, Heart, UserCheck, type LucideIcon } from 'lucide-react';
import { cn } from '../../lib/utils';
import { usePersonalFilterNavigation, type PersonalFilter } from '../../hooks/usePersonalFilterNavigation';

// 활성 색상은 UserProfile 메뉴와 동일. 틴트는 아래로 갈수록 투명해져 박스와 이음새 없이 이어진다.
const TABS: { filter: PersonalFilter; icon: LucideIcon; fillWhenActive: boolean; activeClassName: string }[] = [
    {
        filter: 'bookmarked',
        icon: Bookmark,
        fillWhenActive: true,
        activeClassName: 'from-amber-500/15 text-amber-700 dark:text-amber-300',
    },
    {
        filter: 'attending',
        icon: UserCheck,
        fillWhenActive: false,
        activeClassName: 'from-emerald-500/15 text-emerald-700 dark:text-emerald-300',
    },
    { filter: 'following', icon: Heart, fillWhenActive: true, activeClassName: 'from-primary/15 text-primary' },
];

/**
 * 사이드바 박스 위에 붙는 탭형 개인 필터 바로가기. 한 번에 하나만 활성, 다시 누르면 해제.
 * md 이상에서는 MapPage 컨테이너의 상단 패딩(md:p-6, 24px) 안으로 올라가 박스 윗변이 지도와 맞는다.
 * 1px 내려 박스 윗 테두리와 겹치고, 활성 탭은 아래 테두리를 박스 배경색(card)으로 덮어 박스와 이어진다.
 */
export default function PersonalFilterTabs() {
    const { t } = useTranslation();
    const { activeFilter, toggleFilter } = usePersonalFilterNavigation();

    const labels: Record<PersonalFilter, string> = {
        bookmarked: t('filter.quickTabs.bookmarked', 'Saved'),
        attending: t('filter.quickTabs.attending', 'Going'),
        following: t('filter.quickTabs.following', 'Following'),
    };

    return (
        <div
            role="group"
            aria-label={t('filter.quickTabs.label', 'My events shortcuts')}
            className="relative z-10 flex gap-1 px-3 shrink-0 translate-y-px md:-mt-6"
        >
            {TABS.map(({ filter, icon: Icon, fillWhenActive, activeClassName }) => {
                const isActive = activeFilter === filter;
                return (
                    <button
                        key={filter}
                        type="button"
                        aria-pressed={isActive}
                        onClick={() => toggleFilter(filter)}
                        className={cn(
                            'inline-flex items-center gap-1.5 h-8 md:h-6 px-3 text-xs font-medium rounded-t-lg border border-border transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                            isActive
                                ? cn(
                                    'bg-card bg-gradient-to-b to-transparent border-b-card font-semibold shadow-[0_-2px_4px_-2px_rgb(0_0_0/0.08)]',
                                    activeClassName
                                )
                                : 'bg-muted/60 text-muted-foreground hover:text-foreground hover:bg-muted'
                        )}
                    >
                        <Icon className={cn('h-3.5 w-3.5', isActive && fillWhenActive && 'fill-current')} aria-hidden="true" />
                        {labels[filter]}
                    </button>
                );
            })}
        </div>
    );
}
