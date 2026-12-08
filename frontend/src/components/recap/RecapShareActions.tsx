import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Download, Film, Loader2, Share2 } from 'lucide-react';
import type { UserRecap } from '../../api/generated/model';
import { Button } from '../ui/button';
import { toast } from '../../store/useToastStore';
import { useObjectUrl } from '../../hooks/useObjectUrl';
import { downloadFile } from '../../lib/download';
import { formatLocalizedDate } from '../../lib/utils';
import { buildRecapShareText, buildXPostIntentUrl, getShareOrigin } from '../../lib/share';
import { prefectureName } from '../../lib/prefectures';

interface RecapShareActionsProps {
    recap: UserRecap;
    avatarInitial: string;
}

export default function RecapShareActions({ recap, avatarInitial }: RecapShareActionsProps) {
    const { t, i18n } = useTranslation();
    const [isGenerating, setIsGenerating] = useState(false);
    const [gifFile, setGifFile] = useState<File>();
    const previewUrl = useObjectUrl(gifFile);

    const counts = {
        year: recap.year,
        events: recap.eventCount,
        venues: recap.venueCount,
        regions: recap.regionCount,
        artists: recap.artistCount,
    };
    const stops = recap.timeline.flatMap((e) =>
        e.latitude != null && e.longitude != null
            ? [{
                lat: e.latitude,
                lng: e.longitude,
                dateLabel: formatLocalizedDate({ startTime: e.startTime }, i18n.language, false) ?? '',
                title: e.title,
                venueName: e.venueName,
            }]
            : []
    );

    if (stops.length === 0) return null;

    const handleCreate = async () => {
        setIsGenerating(true);
        try {
            // GIF 인코더와 지도 윤곽 데이터는 이 버튼을 누를 때만 불러온다.
            const { renderRecapGif } = await import('../../lib/recapGif');
            const blob = await renderRecapGif({
                title: t('recap.title', { year: recap.year }),
                statsLine: t('recap.gif.stats', counts),
                brand: 'Eventer Map',
                avatarInitial,
                stops,
            });
            setGifFile(new File([blob], `eventer-map-recap-${recap.year}.gif`, { type: 'image/gif' }));
        } catch {
            toast.error(t('recap.gif.failed'));
        } finally {
            setIsGenerating(false);
        }
    };

    // Web Intent는 파일을 첨부할 수 없으므로 GIF를 저장해 두고 작성 화면을 연다. 첨부는 사용자가 직접 한다.
    const handleShare = () => {
        if (!gifFile) return;
        downloadFile(gifFile);
        const topRegion = recap.topRegions[0];
        const text = buildRecapShareText({
            title: t('recap.title', { year: recap.year }),
            events: t('recap.share.events', { count: recap.eventCount }),
            venues: { label: t('recap.share.venues', { count: recap.venueCount }), top: recap.topVenues[0]?.name },
            regions: {
                label: t('recap.share.regions', { count: recap.regionCount }),
                top: topRegion ? prefectureName(topRegion.prefectureCode, i18n.language) : undefined,
            },
            artists: { label: t('recap.share.artists', { count: recap.artistCount }), top: recap.topArtists[0]?.name },
            topLabel: t('recap.share.top'),
        });
        window.open(buildXPostIntentUrl(text, getShareOrigin()), '_blank', 'noopener,noreferrer');
        toast.info(t('recap.gif.attachHint'));
    };

    return (
        <section className="flex flex-col gap-2 rounded-xl border border-border bg-muted/30 p-3">
            {previewUrl && (
                <img
                    src={previewUrl}
                    alt={t('recap.gif.previewAlt')}
                    className="mx-auto w-full max-w-[240px] rounded-lg border border-border"
                />
            )}
            <div className="flex flex-wrap items-center justify-center gap-2">
                {!gifFile ? (
                    <Button size="sm" onClick={handleCreate} disabled={isGenerating}>
                        {isGenerating ? <Loader2 className="mr-1 h-4 w-4 animate-spin" /> : <Film className="mr-1 h-4 w-4" />}
                        {isGenerating ? t('recap.gif.generating') : t('recap.gif.create')}
                    </Button>
                ) : (
                    <>
                        <Button size="sm" onClick={handleShare}>
                            <Share2 className="mr-1 h-4 w-4" />
                            {t('recap.gif.shareX')}
                        </Button>
                        <Button size="sm" variant="outline" onClick={() => downloadFile(gifFile)}>
                            <Download className="mr-1 h-4 w-4" />
                            {t('recap.gif.save')}
                        </Button>
                    </>
                )}
            </div>
        </section>
    );
}
