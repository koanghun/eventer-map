import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Building2, ChevronLeft, ChevronRight, MapPin, Mic2, Ticket } from 'lucide-react';
import { useGetUsersMeRecap } from '../../api/generated/user/user';
import type { UserRecap } from '../../api/generated/model';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '../ui/dialog';
import { Button } from '../ui/button';
import RecapShareActions from './RecapShareActions';
import RecapTour from './RecapTour';
import { prefectureName } from '../../lib/prefectures';
import { cn } from '../../lib/utils';

const MIN_YEAR = 2000;

interface RecapDialogProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    avatarInitial: string;
}

export default function RecapDialog({ open, onOpenChange, avatarInitial }: RecapDialogProps) {
    const { t } = useTranslation();
    const currentYear = new Date().getFullYear();
    const [year, setYear] = useState(currentYear);
    const { data: recap, isLoading, isError } = useGetUsersMeRecap({ year }, { query: { enabled: open } });

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-3xl bg-background text-foreground">
                <DialogHeader>
                    <div className="flex items-center gap-2 pr-8">
                        <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8"
                            onClick={() => setYear(year - 1)}
                            disabled={year <= MIN_YEAR}
                            aria-label={t('recap.prevYear')}
                        >
                            <ChevronLeft className="h-4 w-4" />
                        </Button>
                        <DialogTitle className="text-xl font-bold tabular-nums">{t('recap.title', { year })}</DialogTitle>
                        <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8"
                            onClick={() => setYear(year + 1)}
                            disabled={year >= currentYear}
                            aria-label={t('recap.nextYear')}
                        >
                            <ChevronRight className="h-4 w-4" />
                        </Button>
                    </div>
                    <DialogDescription>{t('recap.description', { year })}</DialogDescription>
                </DialogHeader>

                {isLoading ? (
                    <p className="py-10 text-center text-sm text-muted-foreground">{t('recap.loading')}</p>
                ) : isError || !recap ? (
                    <p className="py-10 text-center text-sm text-muted-foreground">{t('recap.loadFailed')}</p>
                ) : recap.eventCount === 0 ? (
                    <p className="py-10 text-center text-sm text-muted-foreground">{t('recap.empty', { year })}</p>
                ) : (
                    <RecapBody key={year} recap={recap} avatarInitial={avatarInitial} />
                )}
            </DialogContent>
        </Dialog>
    );
}

function RecapBody({ recap, avatarInitial }: { recap: UserRecap; avatarInitial: string }) {
    const { t, i18n } = useTranslation();
    const [tourKey, setTourKey] = useState(0);
    const tourEvents = recap.timeline.filter((e) => e.latitude != null && e.longitude != null);

    const stats = [
        { key: 'events', icon: Ticket, value: recap.eventCount },
        { key: 'venues', icon: Building2, value: recap.venueCount },
        { key: 'regions', icon: MapPin, value: recap.regionCount },
        { key: 'artists', icon: Mic2, value: recap.artistCount },
    ];
    const maxMonthly = Math.max(1, ...recap.monthlyEventCounts);

    return (
        <div className="flex flex-col gap-5 min-w-0">
            {tourEvents.length > 0 ? (
                <RecapTour
                    key={tourKey}
                    events={tourEvents}
                    avatarInitial={avatarInitial}
                    onReplay={() => setTourKey(tourKey + 1)}
                />
            ) : (
                <p className="rounded-xl border border-border bg-muted/30 p-4 text-center text-sm text-muted-foreground">
                    {t('recap.noMapEvents')}
                </p>
            )}

            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
                {stats.map(({ key, icon: Icon, value }) => (
                    <div key={key} className="rounded-xl border border-border bg-muted/30 p-3">
                        <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                            <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                            {t(`recap.stats.${key}`)}
                        </div>
                        <p className="mt-1 text-2xl font-bold tabular-nums">{value}</p>
                    </div>
                ))}
            </div>

            <section aria-label={t('recap.monthly')}>
                <h3 className="mb-2 text-sm font-semibold">{t('recap.monthly')}</h3>
                <div className="grid grid-cols-12 gap-1 items-end h-24">
                    {recap.monthlyEventCounts.map((count, i) => (
                        <div key={i} className="flex h-full flex-col items-center justify-end gap-1">
                            <span className="text-[10px] tabular-nums text-muted-foreground">{count > 0 ? count : ''}</span>
                            <div
                                className={cn('w-full rounded-t', count > 0 ? 'bg-primary' : 'bg-muted')}
                                style={{ height: `${Math.max(4, (count / maxMonthly) * 100)}%` }}
                            />
                            <span className="text-[10px] tabular-nums text-muted-foreground">{i + 1}</span>
                        </div>
                    ))}
                </div>
            </section>

            <div className="grid gap-3 sm:grid-cols-3">
                <RankedList
                    title={t('recap.topVenues')}
                    items={recap.topVenues.map((v) => ({ key: v.venueId, label: v.name, count: v.eventCount }))}
                />
                <RankedList
                    title={t('recap.topRegions')}
                    items={recap.topRegions.map((r) => ({
                        key: String(r.prefectureCode),
                        label: prefectureName(r.prefectureCode, i18n.language),
                        count: r.eventCount,
                    }))}
                />
                <RankedList
                    title={t('recap.topArtists')}
                    items={recap.topArtists.map((a) => ({ key: a.artistId, label: a.name, count: a.eventCount }))}
                />
            </div>

            <RecapShareActions recap={recap} avatarInitial={avatarInitial} />
        </div>
    );
}

function RankedList({ title, items }: { title: string; items: { key: string; label: string; count: number }[] }) {
    const { t } = useTranslation();
    return (
        <section className="rounded-xl border border-border bg-muted/30 p-3 min-w-0">
            <h3 className="mb-2 text-sm font-semibold">{title}</h3>
            {items.length === 0 ? (
                <p className="text-xs text-muted-foreground">{t('recap.noData')}</p>
            ) : (
                <ol className="flex flex-col gap-1.5">
                    {items.map((item, i) => (
                        <li key={item.key} className="flex items-center gap-2 text-sm min-w-0">
                            <span className={cn('w-4 shrink-0 text-xs font-bold tabular-nums', i === 0 ? 'text-primary' : 'text-muted-foreground')}>
                                {i + 1}
                            </span>
                            <span className="flex-1 truncate" title={item.label}>{item.label}</span>
                            <span className="shrink-0 text-xs tabular-nums text-muted-foreground">{item.count}</span>
                        </li>
                    ))}
                </ol>
            )}
        </section>
    );
}
