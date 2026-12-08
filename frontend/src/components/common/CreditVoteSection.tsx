import { ThumbsDown, ThumbsUp, ShieldCheck, AlertTriangle } from 'lucide-react';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { useAuth } from '../../context/AuthContext';
import { toast } from '../../store/useToastStore';
import { cn } from '../../lib/utils';
import { Button } from '../ui/button';
import {
    getGetEventsEventIdQueryKey,
    getGetEventsQueryKey,
    usePutEventsEventIdCredit,
} from '../../api/generated/events/events';
import {
    getGetArtistsArtistIdQueryKey,
    getGetArtistsQueryKey,
    usePutArtistsArtistIdCredit,
} from '../../api/generated/artists/artists';
import {
    getGetVenuesVenueIdQueryKey,
    usePutVenuesVenueIdCredit,
} from '../../api/generated/venues/venues';
import type { ModificationEntityType } from '../../api/generated/model';

interface CreditVoteSectionProps {
    entityType: ModificationEntityType;
    entityId: string;
    status?: string;
    authorId?: string | null;
    creditScore?: number;
    creditCount?: number;
    myCreditScore?: number;
    highCreditSince?: string | null;
    lowCreditSince?: string | null;
}

export function CreditVoteSection({
    entityType,
    entityId,
    status,
    authorId,
    creditScore = 0,
    creditCount = 0,
    myCreditScore = 0,
    highCreditSince,
    lowCreditSince,
}: CreditVoteSectionProps) {
    const { t } = useTranslation();
    const { isAuthenticated, user } = useAuth();
    const queryClient = useQueryClient();

    const invalidate = () => {
        if (entityType === 'EVENT') {
            queryClient.invalidateQueries({ queryKey: getGetEventsEventIdQueryKey(entityId) });
            queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() });
        } else if (entityType === 'ARTIST') {
            queryClient.invalidateQueries({ queryKey: getGetArtistsArtistIdQueryKey(entityId) });
            queryClient.invalidateQueries({ queryKey: getGetArtistsQueryKey() });
        } else {
            queryClient.invalidateQueries({ queryKey: getGetVenuesVenueIdQueryKey(entityId) });
            queryClient.invalidateQueries({ queryKey: ['/venues'] });
        }
    };

    const onError = (err: unknown) => {
        toast.apiError(err, t('credit.voteFailed', 'Failed to submit credit vote.'));
    };

    const eventCreditMutation = usePutEventsEventIdCredit({
        mutation: { onSuccess: invalidate, onError },
    });
    const artistCreditMutation = usePutArtistsArtistIdCredit({
        mutation: { onSuccess: invalidate, onError },
    });
    const venueCreditMutation = usePutVenuesVenueIdCredit({
        mutation: { onSuccess: invalidate, onError },
    });

    const isPending =
        eventCreditMutation.isPending ||
        artistCreditMutation.isPending ||
        venueCreditMutation.isPending;

    const isAuthor = Boolean(user?.id && authorId && user.id === authorId);
    // 크레딧 투표는 승인 전(PENDING) 데이터에만 받습니다.
    const isVotingOpen = status === 'PENDING';

    const handleVote = (targetScore: 1 | -1) => {
        if (!isAuthenticated) {
            toast.info(t('common.loginRequired', 'Login is required.'));
            return;
        }
        if (isAuthor) {
            toast.info(t('credit.selfVoteNotAllowed', 'Authors cannot vote on their own submission.'));
            return;
        }
        const nextScore = myCreditScore === targetScore ? 0 : targetScore;
        if (entityType === 'EVENT') {
            eventCreditMutation.mutate({ eventId: entityId, data: { score: nextScore } });
        } else if (entityType === 'ARTIST') {
            artistCreditMutation.mutate({ artistId: entityId, data: { score: nextScore } });
        } else {
            venueCreditMutation.mutate({ venueId: entityId, data: { score: nextScore } });
        }
    };

    return (
        <div className="rounded-lg border border-border/70 bg-muted/20 p-2.5 space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1 min-w-0">
                    <span className="text-xs font-semibold text-foreground min-w-0">
                        {t('credit.title', 'Data Credit Score')}
                    </span>
                    <span
                        className={cn(
                            'text-xs font-bold tabular-nums px-1.5 py-0.5 rounded',
                            creditScore > 0
                                ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                                : creditScore < 0
                                  ? 'bg-destructive/15 text-destructive'
                                  : 'bg-muted text-muted-foreground'
                        )}
                    >
                        {creditScore > 0 ? `+${creditScore}` : creditScore}
                    </span>
                    <span className="text-[11px] text-muted-foreground">
                        ({t('credit.votesCount', { count: creditCount, defaultValue: '{{count}} votes' })})
                    </span>
                </div>

                {isVotingOpen && (
                    <div className="flex items-center gap-1 shrink-0">
                        <Button
                            type="button"
                            size="sm"
                            variant={myCreditScore === 1 ? 'default' : 'outline'}
                            disabled={isPending || isAuthor}
                            onClick={() => handleVote(1)}
                            className="h-7 px-2 text-xs gap-1"
                            title={isAuthor ? t('credit.selfVoteNotAllowed', 'Authors cannot vote on their own submission.') : undefined}
                        >
                            <ThumbsUp className="w-3 h-3" />
                            <span>+1</span>
                        </Button>
                        <Button
                            type="button"
                            size="sm"
                            variant={myCreditScore === -1 ? 'destructive' : 'outline'}
                            disabled={isPending || isAuthor}
                            onClick={() => handleVote(-1)}
                            className="h-7 px-2 text-xs gap-1"
                            title={isAuthor ? t('credit.selfVoteNotAllowed', 'Authors cannot vote on their own submission.') : undefined}
                        >
                            <ThumbsDown className="w-3 h-3" />
                            <span>-1</span>
                        </Button>
                    </div>
                )}
            </div>

            {status === 'PENDING' && highCreditSince && (
                <div className="flex items-center gap-1.5 text-[11px] text-emerald-700 dark:text-emerald-300">
                    <ShieldCheck className="w-3.5 h-3.5 shrink-0" />
                    <span className="min-w-0 break-words">{t('credit.promotePending', 'Will be automatically promoted to official data if high credit is sustained for 24 hours.')}</span>
                </div>
            )}

            {status === 'PENDING' && lowCreditSince && (
                <div className="flex items-center gap-1.5 text-[11px] text-destructive">
                    <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
                    <span className="min-w-0 break-words">{t('credit.deletePending', 'Will be automatically deleted if low credit is sustained for 24 hours.')}</span>
                </div>
            )}
        </div>
    );
}
