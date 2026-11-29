import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { format } from 'date-fns';
import { useAuth } from '../../context/AuthContext';
import { useEventStore } from '../../store/useEventStore';
import { GetEventsMyAction } from '../../api/generated/model';
import { cn } from '../../lib/utils';
import { Popover, PopoverContent, PopoverTrigger } from '../ui/popover';
import { Button } from '../ui/button';
import { LogOut, UserCog, Bookmark, UserCheck, Heart, Check, Coins } from 'lucide-react';
import ProfileSettingsModal from './ProfileSettingsModal';
import LevelBadge from './LevelBadge';
import { levelProgressPercent } from '../../lib/userLevel';

export default function UserProfile() {
    const { t } = useTranslation();
    const { user, logout, refreshUser } = useAuth();
    const location = useLocation();
    const navigate = useNavigate();
    const [searchParams] = useSearchParams();
    const clearSelection = useEventStore((state) => state.clearSelection);
    const [isOpen, setIsOpen] = useState(false);
    const [isSettingsOpen, setIsSettingsOpen] = useState(false);

    if (!user) return null;

    const activeMyAction = location.pathname === '/' ? searchParams.get('myAction') : null;
    const isFollowingArtistsActive =
        location.pathname === '/' && searchParams.get('followingArtists') === 'true';
    const isBookmarkedActive = activeMyAction === GetEventsMyAction.bookmarked;
    const isAttendingActive = activeMyAction === GetEventsMyAction.attending;

    const navigateWithUpdatedParams = (updater: (nextParams: URLSearchParams) => void) => {
        setIsOpen(false);
        clearSelection();

        const nextParams = new URLSearchParams(location.pathname === '/' ? location.search : '');
        updater(nextParams);

        const query = nextParams.toString();
        navigate(query ? `/?${query}` : '/', { replace: location.pathname === '/' });
    };

    const deleteParams = (params: URLSearchParams, keys: string[]) => {
        keys.forEach((key) => params.delete(key));
    };

    const handleSelectMyAction = (action: GetEventsMyAction) => {
        const isTogglingOff = location.pathname === '/' && activeMyAction === action;

        navigateWithUpdatedParams((nextParams) => {
            if (isTogglingOff) {
                deleteParams(nextParams, ['myAction', 'followingArtists', 'newEventsSince', 'start', 'end']);
            } else {
                deleteParams(nextParams, [
                    'followingArtists',
                    'newEventsSince',
                    'artistId',
                    'artistName',
                    'venueId',
                    'venueName',
                    'start',
                    'end',
                ]);
                nextParams.set('myAction', action);
            }
        });
    };

    const handleSelectFollowingArtists = () => {
        navigateWithUpdatedParams((nextParams) => {
            if (isFollowingArtistsActive) {
                deleteParams(nextParams, ['followingArtists', 'newEventsSince', 'start', 'end']);
            } else {
                deleteParams(nextParams, [
                    'newEventsSince',
                    'myAction',
                    'artistId',
                    'artistName',
                    'venueId',
                    'venueName',
                    'end',
                ]);
                nextParams.set('followingArtists', 'true');
                if (!nextParams.get('start')) {
                    nextParams.set('start', format(new Date(), 'yyyy-MM-dd'));
                }
            }
        });
    };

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
                            {(user.displayName?.[0] || user.email?.[0] || user.xUsername?.[0] || '?').toUpperCase()}
                        </div>
                    </button>
                </PopoverTrigger>
                <PopoverContent className="w-64 p-2 bg-popover text-popover-foreground border border-border shadow-xl rounded-2xl mt-2" align="end">
                    <div className="flex flex-col gap-3 p-2 min-w-0">
                        <div className="flex flex-col space-y-1 pb-3 border-b border-border min-w-0">
                            <div className="flex items-center gap-1.5 min-w-0">
                                <LevelBadge level={level} isAdmin={user.role === 'ADMIN'} />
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
                                <span className="text-muted-foreground">{t('points.tokens', 'Tokens')}</span>
                                <span className="inline-flex items-center gap-1 font-semibold tabular-nums">
                                    <Coins className="h-3.5 w-3.5 text-amber-500" aria-hidden="true" />
                                    {user.tokens ?? 0}
                                </span>
                            </div>
                        </div>


                        <div className="flex flex-col gap-1 pb-2 border-b border-border">
                            <Button
                                variant="ghost"
                                className={cn(
                                    'w-full justify-start text-sm h-9 px-2 text-foreground',
                                    isBookmarkedActive && 'bg-amber-500/10 text-amber-700 dark:text-amber-300 font-semibold hover:bg-amber-500/15'
                                )}
                                onClick={() => handleSelectMyAction(GetEventsMyAction.bookmarked)}
                            >
                                <Bookmark className={cn('mr-2 h-4 w-4', isBookmarkedActive && 'fill-current')} />
                                <span>{t('profile.bookmarkedEvents', 'Bookmarked Events')}</span>
                                {isBookmarkedActive && <Check className="ml-auto h-4 w-4" />}
                            </Button>
                            <Button
                                variant="ghost"
                                className={cn(
                                    'w-full justify-start text-sm h-9 px-2 text-foreground',
                                    isAttendingActive && 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300 font-semibold hover:bg-emerald-500/15'
                                )}
                                onClick={() => handleSelectMyAction(GetEventsMyAction.attending)}
                            >
                                <UserCheck className="mr-2 h-4 w-4" />
                                <span>{t('profile.participatedEvents', 'Participated Events')}</span>
                                {isAttendingActive && <Check className="ml-auto h-4 w-4" />}
                            </Button>
                            <Button
                                variant="ghost"
                                className={cn(
                                    'w-full justify-start text-sm h-9 px-2 text-foreground',
                                    isFollowingArtistsActive && 'bg-primary/10 text-primary font-semibold hover:bg-primary/15'
                                )}
                                onClick={handleSelectFollowingArtists}
                            >
                                <Heart className={cn('mr-2 h-4 w-4', isFollowingArtistsActive && 'fill-current')} />
                                <span>{t('profile.followingArtists', 'Followed Performers')}</span>
                                {isFollowingArtistsActive && <Check className="ml-auto h-4 w-4" />}
                            </Button>
                        </div>

                        <div className="flex flex-col gap-1">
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

            <ProfileSettingsModal
                isOpen={isSettingsOpen}
                onClose={() => setIsSettingsOpen(false)}
            />
        </div>
    );
}
