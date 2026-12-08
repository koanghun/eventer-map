import { buildEventShareText, buildEventShareUrl, buildRecapShareText, buildXPostIntentUrl, toHashtag } from './share';
import i18n, { SUPPORTED_LANGUAGES } from '../i18n/config';

describe('buildEventShareUrl', () => {
    it('points to the /e/ share preview path', () => {
        expect(buildEventShareUrl('https://example.com', 'abc')).toBe('https://example.com/e/abc');
        expect(buildEventShareUrl('https://example.com/', 'abc')).toBe('https://example.com/e/abc');
    });
});

describe('buildEventShareText', () => {
    it('builds lines with event info and source, limiting artists', () => {
        const text = buildEventShareText({
            title: 'Live',
            dateTime: '2026年12月24日 18:00',
            venueName: 'Zepp',
            artistNames: ['A', 'B', 'C', 'D'],
        });
        expect(text).toBe('Live\n📅 2026年12月24日 18:00\n📍 Zepp\n🎤 #A #B #C …\n\n#EventerMap');
    });

    it('dedupes artist hashtags and drops names that cannot form one', () => {
        const text = buildEventShareText({
            title: 'Live',
            artistNames: ['Ado', 'A do', '!!!', '2024'],
        });
        expect(text).toBe('Live\n🎤 #Ado\n\n#EventerMap');
    });

    it('skips missing fields and truncates long titles', () => {
        const text = buildEventShareText({ title: 'x'.repeat(100) });
        const [title, blank, source] = text.split('\n');
        expect(title).toHaveLength(80);
        expect(title.endsWith('…')).toBe(true);
        expect(blank).toBe('');
        expect(source).toBe('#EventerMap');
    });
});

describe('buildRecapShareText', () => {
    it('puts each stat on its own line with the top entry, tagging the top artist', () => {
        expect(
            buildRecapShareText({
                title: '2026年 リキャップ',
                events: '参加したイベント 12件',
                venues: { label: '行った会場 8か所', top: '東京ビッグサイト' },
                regions: { label: '訪れた地域 3か所', top: '東京都' },
                artists: { label: '会った出演者 20人', top: '三木 眞一郎' },
                topLabel: '最多',
            })
        ).toBe(
            '2026年 リキャップ\n🎫 参加したイベント 12件\n🏟️ 行った会場 8か所 · 最多 東京ビッグサイト\n📍 訪れた地域 3か所 · 最多 東京都\n🎤 会った出演者 20人 · 最多 #三木眞一郎\n\n#EventerMap'
        );
    });

    it('omits missing top entries and truncates long names', () => {
        const text = buildRecapShareText({
            title: 'T',
            events: 'E',
            venues: { label: 'V', top: 'あ'.repeat(40) },
            regions: { label: 'R' },
            artists: { label: 'A', top: '123' },
            topLabel: 'top:',
        });
        expect(text).toBe(`T\n🎫 E\n🏟️ V · top: ${'あ'.repeat(15)}…\n📍 R\n🎤 A · top: 123\n\n#EventerMap`);
    });

    // X weighted length: these ranges count 1, everything else (CJK, emoji) 2; the attached URL counts 23 plus a space.
    const xWeight = (text: string) =>
        [...text].reduce((sum, ch) => {
            const cp = ch.codePointAt(0) ?? 0;
            const light =
                cp <= 0x10ff ||
                (cp >= 0x2000 && cp <= 0x200d) ||
                (cp >= 0x2010 && cp <= 0x201f) ||
                (cp >= 0x2032 && cp <= 0x2037);
            return sum + (light ? 1 : 2);
        }, 0);

    it.each(SUPPORTED_LANGUAGES)('stays within the X 280 limit with long names (%s)', (lng) => {
        const t = i18n.getFixedT(lng);
        const longName = '鬱'.repeat(40);
        const text = buildRecapShareText({
            title: t('recap.title', { year: 2026 }),
            events: t('recap.share.events', { count: 9999 }),
            venues: { label: t('recap.share.venues', { count: 9999 }), top: longName },
            regions: { label: t('recap.share.regions', { count: 47 }), top: longName },
            artists: { label: t('recap.share.artists', { count: 9999 }), top: longName },
            topLabel: t('recap.share.top'),
        });
        expect(xWeight(text) + 1 + 23).toBeLessThanOrEqual(280);
    });
});

describe('toHashtag', () => {
    it('strips spaces and symbols but keeps CJK, kana marks, digits and underscores', () => {
        expect(toHashtag('YOASOBI')).toBe('#YOASOBI');
        expect(toHashtag('Mrs. GREEN APPLE')).toBe('#MrsGREENAPPLE');
        expect(toHashtag('ヨルシカ・n-buna')).toBe('#ヨルシカnbuna');
        expect(toHashtag('아이유')).toBe('#아이유');
        expect(toHashtag('ずっと真夜中でいいのに。')).toBe('#ずっと真夜中でいいのに');
        expect(toHashtag('ポルノ_グラフィティ 2')).toBe('#ポルノ_グラフィティ2');
    });

    it('returns null when nothing taggable remains', () => {
        expect(toHashtag('---')).toBeNull();
        expect(toHashtag('1999')).toBeNull();
    });
});

describe('buildXPostIntentUrl', () => {
    it('encodes text and url as query params of the X post intent', () => {
        const url = new URL(buildXPostIntentUrl('A & B\n#tag', 'https://example.com/?eventId=1'));
        expect(url.origin + url.pathname).toBe('https://x.com/intent/post');
        expect(url.searchParams.get('text')).toBe('A & B\n#tag');
        expect(url.searchParams.get('url')).toBe('https://example.com/?eventId=1');
    });
});
