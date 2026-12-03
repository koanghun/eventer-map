import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useQueryClient } from '@tanstack/react-query';
import { Loader2, Minus, Plus } from 'lucide-react';
import { useAuth } from '../../context/AuthContext';
import { toast } from '../../store/useToastStore';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '../ui/dialog';
import UltraOrangeIcon from '../common/UltraOrangeIcon';
import { cn, getLocaleTag } from '../../lib/utils';
import { MAX_ULTRA_ORANGE_PER_USE, ULTRA_ORANGE_MINUTES_PER_UNIT, getUltraOrangeDuration } from '../../lib/ultraOrange';
import { useRemainingMs } from '../../hooks/useRemainingMs';
import {
    usePostEventsEventIdUltraOrange,
    getGetEventsEventIdQueryKey,
    getGetEventsQueryKey,
} from '../../api/generated/events/events';
import { getGetUsersMeFollowingArtistsEventsQueryKey } from '../../api/generated/user/user';

const PRESET_AMOUNTS = [1, 5, 10];

interface UltraOrangeSectionProps {
    eventId: string;
    activeCount: number;
    expiresAt?: string | null;
    /** UO는 승인(APPROVED)된 이벤트에만 사용할 수 있다 */
    isApproved: boolean;
    /** 이벤트 종료 시각 (지나면 꺾기 비활성화) */
    eventEndsAt?: string | null;
}

export default function UltraOrangeSection({ eventId, activeCount, expiresAt, isApproved, eventEndsAt }: UltraOrangeSectionProps) {
    const { t, i18n } = useTranslation();
    const queryClient = useQueryClient();
    const { isAuthenticated, user, refreshUser } = useAuth();
    const [isOpen, setIsOpen] = useState(false);
    const [amount, setAmount] = useState(1);
    // 꺾기 성공 시 버튼의 케미컬 라이트가 번쩍이는 연출 (애니메이션 종료 시 해제)
    const [snapKey, setSnapKey] = useState(0);
    const [isSnapping, setIsSnapping] = useState(false);

    // 회수로 생긴 음수 잔액(빚)도 그대로 보여준다
    const balance = user?.tokens ?? 0;
    // 관리자는 UO 무제한 (서버도 차감하지 않음), 1회 최대치만 적용
    const isUnlimited = user?.role === 'ADMIN';
    const maxAmount = isUnlimited ? MAX_ULTRA_ORANGE_PER_USE : Math.min(Math.max(0, balance), MAX_ULTRA_ORANGE_PER_USE);
    const balanceText = isUnlimited ? t('ultraOrange.unlimited', 'Unlimited') : String(balance);
    const duration = getUltraOrangeDuration(amount);
    const durationText = [
        duration.hours > 0 ? t('ultraOrange.durationHours', { count: duration.hours, defaultValue: '{{count}}h' }) : null,
        duration.minutes > 0 ? t('ultraOrange.durationMinutes', { count: duration.minutes, defaultValue: '{{count}}m' }) : null,
    ]
        .filter(Boolean)
        .join(' ');
    const statusId = useId();
    // 만료되면 서버 재조회 전이라도 바로 꺼지도록 남은 시간을 직접 센다
    const remainingMs = useRemainingMs(activeCount > 0 ? expiresAt : null);
    const isActive = activeCount > 0 && remainingMs > 0;
    const isLit = isActive || isSnapping;
    // 종료 시각을 모르면 서버 판단(409)에 맡긴다
    const untilEventEndsMs = useRemainingMs(eventEndsAt);
    const hasEnded = Boolean(eventEndsAt) && untilEventEndsMs === 0;
    const blockedReason = !isApproved
        ? t('ultraOrange.notApproved', 'UO can only be snapped for approved events.')
        : hasEnded
            ? t('ultraOrange.ended', 'This event has ended.')
            : null;
    // 남은 시간 바: 현재 누적 개수로 채울 수 있는 최대 시간 대비 남은 비율
    const remainingRatio = isActive
        ? Math.min(1, remainingMs / (activeCount * ULTRA_ORANGE_MINUTES_PER_UNIT * 60_000))
        : 0;
    const formattedExpiresAt = expiresAt
        ? new Date(expiresAt).toLocaleString(getLocaleTag(i18n.language), {
            month: 'short',
            day: 'numeric',
            hour: '2-digit',
            minute: '2-digit',
        })
        : null;

    const mutation = usePostEventsEventIdUltraOrange({
        mutation: {
            onSuccess: (result) => {
                setIsOpen(false);
                setSnapKey((prev) => prev + 1);
                setIsSnapping(true);
                queryClient.invalidateQueries({ queryKey: getGetEventsEventIdQueryKey(eventId) });
                queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() });
                queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsEventsQueryKey() });
                void refreshUser();
                toast.success(
                    t('ultraOrange.success', {
                        count: result.ultraOrangeCount,
                        defaultValue: 'Snapped! This event is glowing with {{count}} UO.',
                    })
                );
            },
            onError: (err) => {
                toast.apiError(err, t('ultraOrange.failed', 'Failed to snap UO.'));
            },
        },
    });

    const clampAmount = (value: number) => Math.min(Math.max(1, Math.floor(value) || 1), Math.max(1, maxAmount));

    const handleOpen = () => {
        if (blockedReason) return;
        if (!isAuthenticated) {
            toast.info(t('auth.loginRequired', 'Login is required'));
            return;
        }
        setAmount(1);
        setIsOpen(true);
        // 보유량은 다른 화면의 액션으로 바뀌므로 열 때 최신 값을 받아온다
        void refreshUser();
    };

    const handleConfirm = () => {
        if (mutation.isPending || maxAmount < 1) return;
        mutation.mutate({ eventId, data: { amount: clampAmount(amount) } });
    };

    return (
        <div className="flex flex-col">
            <Button
                type="button"
                variant="outline"
                onClick={handleOpen}
                disabled={Boolean(blockedReason)}
                aria-label={t('ultraOrange.snapButton', 'Snap UO')}
                aria-describedby={isActive || blockedReason ? statusId : undefined}
                className={cn(
                    'group relative w-full h-auto min-h-12 justify-start gap-3 rounded-xl px-2.5 py-2 text-left whitespace-normal',
                    // 라이트: 흰 바탕 + 주황 테두리 / 다크: 반투명 유리
                    'border-orange-300 bg-white text-orange-700 hover:bg-orange-50 hover:text-orange-800',
                    'dark:border-orange-500/40 dark:bg-slate-900/60 dark:text-orange-200 dark:backdrop-blur-md dark:hover:bg-slate-900/80 dark:hover:text-orange-100',
                    // 평소에는 절제, 마우스를 올렸을 때와 꺾었을 때만 강하게 빛남
                    'shadow-sm transition-shadow hover:shadow-[0_0_18px_rgba(255,138,0,0.35)]',
                    '[&_svg]:size-7',
                    isSnapping && 'uo-button-flash'
                )}
            >
                <span
                    data-testid="uo-socket"
                    data-lit={isLit}
                    className={cn(
                        'relative grid size-9 shrink-0 place-items-center rounded-full ring-1 transition-colors duration-500',
                        isLit
                            ? // 라이트: 따뜻한 주황 그라데이션 + 안쪽 발광 / 다크: 어두운 홈에서 빛이 또렷하게
                              'bg-gradient-to-br from-white to-orange-100 ring-orange-400 shadow-[inset_0_0_8px_rgba(255,138,0,0.3)] dark:bg-none dark:bg-black/60 dark:ring-orange-400/70 dark:shadow-none'
                            : 'bg-orange-50 ring-orange-200 dark:bg-slate-800 dark:ring-slate-700'
                    )}
                >
                    {isSnapping && (
                        <span
                            key={`burst-${snapKey}`}
                            data-testid="uo-snap-burst"
                            aria-hidden="true"
                            className="uo-burst pointer-events-none absolute inset-0 rounded-full"
                            onAnimationEnd={() => setIsSnapping(false)}
                        />
                    )}
                    <UltraOrangeIcon
                        key={`icon-${snapKey}`}
                        lit={isLit}
                        className={isSnapping ? 'uo-snap' : isLit ? 'uo-idle-glow' : 'uo-unlit'}
                    />
                </span>
                <span className="flex min-w-0 flex-1 flex-col">
                    <span className="text-sm font-bold tracking-wide">{t('ultraOrange.snapButton', 'Snap UO')}</span>
                    {isActive ? (
                        <span
                            id={statusId}
                            className="truncate text-[11px] font-medium tabular-nums text-orange-600/90 dark:text-orange-300/80"
                        >
                            {t('ultraOrange.activeCount', { count: activeCount, defaultValue: '{{count}} UO' })}
                            {formattedExpiresAt &&
                                ` · ${t('ultraOrange.until', { time: formattedExpiresAt, defaultValue: 'Glowing until {{time}}' })}`}
                        </span>
                    ) : (
                        blockedReason && (
                            <span id={statusId} className="text-[11px] font-medium text-muted-foreground">
                                {blockedReason}
                            </span>
                        )
                    )}
                </span>
                {isAuthenticated && (
                    <span
                        className={cn(
                            'shrink-0 rounded-full px-2 py-0.5 text-[11px] font-semibold tabular-nums',
                            balance < 0 && !isUnlimited
                                ? 'bg-destructive/10 text-destructive'
                                : 'bg-orange-100 text-orange-700 dark:bg-orange-500/15 dark:text-orange-200'
                        )}
                    >
                        {t('ultraOrange.balanceShort', { count: balance, amount: balanceText, defaultValue: '{{amount}} owned' })}
                    </span>
                )}
                {isActive && (
                    <span aria-hidden="true" className="absolute inset-x-0 bottom-0 h-[3px] overflow-hidden rounded-b-xl bg-orange-500/15">
                        <span
                            data-testid="uo-remaining-bar"
                            className="block h-full bg-gradient-to-r from-orange-500 to-amber-300 shadow-[0_0_6px_rgba(255,138,0,0.8)]"
                            style={{ width: `${remainingRatio * 100}%`, transition: 'width 30s linear' }}
                        />
                    </span>
                )}
            </Button>

            <Dialog open={isOpen} onOpenChange={(open) => !mutation.isPending && setIsOpen(open)}>
                <DialogContent className="max-w-sm">
                    <DialogHeader>
                        <DialogTitle className="flex items-center gap-2">
                            <UltraOrangeIcon className="h-5 w-5" />
                            {t('ultraOrange.dialogTitle', 'How many UO will you snap?')}
                        </DialogTitle>
                        <DialogDescription>
                            {t(
                                'ultraOrange.dialogDescription',
                                'The event icon glows bright orange and is shown first on the map regardless of the search dates. The more you snap, the brighter and longer it glows (10 minutes each).'
                            )}
                        </DialogDescription>
                    </DialogHeader>

                    <div className="flex items-center justify-between text-sm">
                        <span className="text-muted-foreground">{t('ultraOrange.balance', 'UO owned')}</span>
                        <span className={cn('inline-flex items-center gap-1 font-semibold tabular-nums', balance < 0 && !isUnlimited && 'text-destructive')}>
                            <UltraOrangeIcon className="h-4 w-4" />
                            {balanceText}
                        </span>
                    </div>

                    {maxAmount < 1 ? (
                        <p className="rounded-lg bg-muted px-3 py-2 text-sm text-muted-foreground">
                            {t('ultraOrange.noBalance', 'You have no UO to snap. Earn them by adding and joining events.')}
                        </p>
                    ) : (
                        <div className="flex flex-col gap-3">
                            <div className="flex items-center gap-2">
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="icon"
                                    className="h-10 w-10 shrink-0"
                                    onClick={() => setAmount((prev) => clampAmount(prev - 1))}
                                    disabled={amount <= 1}
                                    aria-label={t('ultraOrange.decrease', 'Decrease')}
                                >
                                    <Minus className="h-4 w-4" />
                                </Button>
                                <Input
                                    type="number"
                                    inputMode="numeric"
                                    min={1}
                                    max={maxAmount}
                                    value={amount}
                                    onChange={(e) => setAmount(clampAmount(Number(e.target.value)))}
                                    className="text-center text-lg font-bold tabular-nums"
                                    aria-label={t('ultraOrange.amountLabel', 'Number to snap')}
                                />
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="icon"
                                    className="h-10 w-10 shrink-0"
                                    onClick={() => setAmount((prev) => clampAmount(prev + 1))}
                                    disabled={amount >= maxAmount}
                                    aria-label={t('ultraOrange.increase', 'Increase')}
                                >
                                    <Plus className="h-4 w-4" />
                                </Button>
                            </div>
                            <div className="flex flex-wrap gap-1.5">
                                {PRESET_AMOUNTS.filter((n) => n < maxAmount).map((n) => (
                                    <Button
                                        key={n}
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        className={cn('h-7 flex-1 text-xs', amount === n && 'border-orange-500 text-orange-600 dark:text-orange-400')}
                                        onClick={() => setAmount(n)}
                                    >
                                        {n}
                                    </Button>
                                ))}
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    className={cn('h-7 flex-1 text-xs', amount === maxAmount && 'border-orange-500 text-orange-600 dark:text-orange-400')}
                                    onClick={() => setAmount(maxAmount)}
                                >
                                    {t('ultraOrange.max', { count: maxAmount, defaultValue: 'Max ({{count}})' })}
                                </Button>
                            </div>
                            <p className="text-xs text-muted-foreground">
                                {t('ultraOrange.durationHint', { duration: durationText, defaultValue: '+{{duration}} of glow' })}
                            </p>
                            <Button
                                type="button"
                                onClick={handleConfirm}
                                disabled={mutation.isPending}
                                className={cn(
                                    'w-full gap-2 border font-bold [&_svg]:size-5',
                                    // 라이트: 밝은 주황 그라데이션 / 다크: 어두운 유리 + 주황 테두리
                                    'bg-gradient-to-r from-orange-500 to-amber-500 text-white border-orange-600/30 shadow-[0_4px_14px_rgba(255,138,0,0.4)] hover:from-orange-600 hover:to-amber-500',
                                    'dark:from-slate-950 dark:via-slate-900 dark:to-orange-950 dark:text-orange-100 dark:border-orange-500/70 dark:shadow-[0_0_14px_rgba(255,138,0,0.35)] dark:hover:from-slate-900 dark:hover:to-orange-900'
                                )}
                            >
                                {mutation.isPending ? (
                                    <Loader2 className="h-4 w-4 animate-spin" />
                                ) : (
                                    // 라이트에서는 주황 바탕에 묻히지 않도록 흰 원 안에 둔다
                                    <span className="grid place-items-center rounded-full bg-white/95 p-0.5 dark:bg-transparent dark:p-0">
                                        <UltraOrangeIcon className="uo-idle-glow" />
                                    </span>
                                )}
                                {t('ultraOrange.confirm', { count: amount, defaultValue: 'Snap {{count}}' })}
                            </Button>
                        </div>
                    )}
                </DialogContent>
            </Dialog>
        </div>
    );
}
