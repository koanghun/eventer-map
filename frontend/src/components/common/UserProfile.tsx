import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAuth } from '../../context/AuthContext';
import { Popover, PopoverContent, PopoverTrigger } from '../ui/popover';
import { Button } from '../ui/button';
import { Flag, LogOut, Sparkles, UserCog } from 'lucide-react';
import ProfileSettingsModal from './ProfileSettingsModal';
import RecapDialog from '../recap/RecapDialog';
import ContentReportsDialog from './ContentReportsDialog';
import LevelBadge from './LevelBadge';
import UltraOrangeIcon from './UltraOrangeIcon';
import { levelProgressPercent } from '../../lib/userLevel';
import { cn } from '../../lib/utils';

export default function UserProfile() {
    const { t } = useTranslation();
    const { user, logout, refreshUser } = useAuth();
    const [isOpen, setIsOpen] = useState(false);
    const [isSettingsOpen, setIsSettingsOpen] = useState(false);
    const [isRecapOpen, setIsRecapOpen] = useState(false);
    const [isReportsOpen, setIsReportsOpen] = useState(false);

    if (!user) return null;

    const handleOpenChange = (open: boolean) => {
        setIsOpen(open);
        // 포인트는 다른 화면의 액션으로 바뀌므로 열 때마다 최신 프로필을 받아옵니다.
        if (open) void refreshUser();
    };

    const level = user.level ?? 1;
    const experience = user.experience ?? 0;
    const currentLevelExperience = user.currentLevelExperience ?? 0;
    const nextLevelExperience = user.nextLevelExperience ?? 0;
    const progress = levelProgressPercent(experience, currentLevelExperience, nextLevelExperience);

    const handleOpenSettings = () => {
        setIsOpen(false);
        setIsSettingsOpen(true);
    };

    const handleOpenRecap = () => {
        setIsOpen(false);
        setIsRecapOpen(true);
    };

    const avatarInitial = (user.displayName?.[0] || user.email?.[0] || user.xUsername?.[0] || '?').toUpperCase();

    const handleLogout = async () => {
        setIsOpen(false);
        await logout();
    };

    return (
        <div className="relative">
            <Popover open={isOpen} onOpenChange={handleOpenChange}>
                <PopoverTrigger asChild>
                    <button className="flex items-center justify-center w-9 h-9 md:w-10 md:h-10 rounded-full border-2 border-primary overflow-hidden hover:ring-2 hover:ring-primary/30 transition-all focus:outline-none">
                        <div className="w-full h-full bg-primary/10 text-primary flex items-center justify-center font-bold text-lg">
                            {avatarInitial}
                        </div>
                    </button>
                </PopoverTrigger>
                <PopoverContent className="w-64 p-2 bg-popover text-popover-foreground border border-border shadow-xl rounded-2xl mt-2" align="end">
                    <div className="flex flex-col gap-3 p-2 min-w-0">
                        <div className="flex flex-col space-y-1 pb-3 border-b border-border min-w-0">
                            <div className="flex items-center gap-1.5 min-w-0">
                                <LevelBadge level={level} isAdmin={user.role === 'ADMIN'} isBot={user.role === 'BOT'} />
                                <p
                                    className="font-semibold text-sm leading-snug truncate"
                                    title={user.displayName || user.email || (user.xUsername ? `@${user.xUsername}` : '')}
                                >
                                    {user.displayName || user.email || (user.xUsername ? `@${user.xUsername}` : '')}
                                </p>
                            </div>
                            <p
                                className="text-xs text-muted-foreground truncate"
                                title={user?.email || (user?.xUsername ? `@${user.xUsername}` : '')}
                            >
                                {user?.email || (user?.xUsername ? `@${user.xUsername}` : '')}
                            </p>
                        </div>

                        <div className="flex flex-col gap-1.5 pb-3 border-b border-border text-xs">
                            <div className="flex items-center justify-between text-muted-foreground">
                                <span>{t('points.experience', 'EXP')}</span>
                                <span className="tabular-nums">
                                    {t('points.experienceProgress', { current: experience, next: nextLevelExperience })}
                                </span>
                            </div>
                            <div
                                className="h-1.5 w-full rounded-full bg-muted overflow-hidden"
                                role="progressbar"
                                aria-label={t('points.nextLevelProgress', 'Progress to next level')}
                                aria-valuemin={0}
                                aria-valuemax={100}
                                aria-valuenow={progress}
                            >
                                <div className="h-full rounded-full bg-primary transition-all" style={{ width: `${progress}%` }} />
                            </div>
                            <div className="flex items-center justify-between">
                                <span className="text-muted-foreground">{t('points.tokens', 'UO')}</span>
                                <span className={cn('inline-flex items-center gap-1 font-semibold tabular-nums', (user.tokens ?? 0) < 0 && 'text-destructive')}>
                                    <UltraOrangeIcon className="h-4 w-4" />
                                    {user.tokens ?? 0}
                                </span>
                            </div>
                        </div>


                        <div className="flex flex-col gap-1">
                            <Button variant="ghost" className="w-full justify-start text-sm h-9 px-2 text-foreground" onClick={handleOpenRecap}>
                                <Sparkles className="mr-2 h-4 w-4" />
                                {t('recap.open')}
                            </Button>
                            {user.role === 'ADMIN' && (
                                <Button
                                    variant="ghost"
                                    className="w-full justify-start text-sm h-9 px-2 text-foreground"
                                    onClick={() => {
                                        setIsOpen(false);
                                        setIsReportsOpen(true);
                                    }}
                                >
                                    <Flag className="mr-2 h-4 w-4" />
                                    {t('reports.title', 'Reports')}
                                </Button>
                            )}
                            <Button variant="ghost" className="w-full justify-start text-sm h-9 px-2 text-foreground" onClick={handleOpenSettings}>
                                <UserCog className="mr-2 h-4 w-4" />
                                {t('profile.editTitle', 'Edit Profile')}
                            </Button>
                            <Button variant="ghost" className="w-full justify-start text-sm h-9 px-2 text-red-500 dark:text-red-400 hover:text-red-600 dark:hover:text-red-300 hover:bg-red-500/10 dark:hover:bg-red-400/20" onClick={handleLogout}>
                                <LogOut className="mr-2 h-4 w-4" />
                                {t('auth.logout')}
                            </Button>
                        </div>
                    </div>
                </PopoverContent>
            </Popover>

            {user.role === 'ADMIN' && <ContentReportsDialog open={isReportsOpen} onOpenChange={setIsReportsOpen} />}

            <RecapDialog open={isRecapOpen} onOpenChange={setIsRecapOpen} avatarInitial={avatarInitial} />

            <ProfileSettingsModal
                isOpen={isSettingsOpen}
                onClose={() => setIsSettingsOpen(false)}
            />
        </div>
    );
}
