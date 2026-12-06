import { buildEventShareText, buildEventShareUrl, buildRecapShareText, buildXPostIntentUrl, toHashtag } from './share';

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
    it('lists the stats and each top entry, tagging the top artist', () => {
        expect(
            buildRecapShareText({
                title: '2026年 リキャップ',
                statsLine: 'イベント 12 · 会場 8 · 地域 3 · 出演者 20',
                topVenue: '東京ビッグサイト',
                topRegion: '東京都',
                topArtist: '三木 眞一郎',
            })
        ).toBe('2026年 リキャップ\nイベント 12 · 会場 8 · 地域 3 · 出演者 20\n🏟️ 東京ビッグサイト\n📍 東京都\n🎤 #三木眞一郎\n\n#EventerMap');
    });

    it('skips missing top entries and truncates long names', () => {
        const text = buildRecapShareText({ title: 'T', statsLine: 'S', topVenue: 'あ'.repeat(40), topArtist: '123' });
        expect(text).toBe(`T\nS\n🏟️ ${'あ'.repeat(23)}…\n🎤 123\n\n#EventerMap`);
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
