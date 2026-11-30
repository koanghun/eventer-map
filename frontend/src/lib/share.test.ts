import { buildEventShareText, buildEventShareUrl, buildXPostIntentUrl } from './share';

describe('buildEventShareUrl', () => {
    it('points to the /e/ share preview path', () => {
        expect(buildEventShareUrl('https://example.com', 'abc')).toBe('https://example.com/e/abc');
    });
});

describe('buildEventShareText', () => {
    it('builds lines with event info and source, limiting artists', () => {
        const text = buildEventShareText({
            title: 'Live',
            dateTime: '2026年12月24日 18:00',
            venueName: 'Zepp',
            artistNames: ['A', 'B', 'C', 'D'],
            sourceLine: 'via Eventer Map',
        });
        expect(text).toBe('Live\n📅 2026年12月24日 18:00\n📍 Zepp\n🎤 A, B, C …\n\nvia Eventer Map');
    });

    it('skips missing fields and truncates long titles', () => {
        const text = buildEventShareText({ title: 'x'.repeat(100), sourceLine: 'src' });
        const [title, blank, source] = text.split('\n');
        expect(title).toHaveLength(80);
        expect(title.endsWith('…')).toBe(true);
        expect(blank).toBe('');
        expect(source).toBe('src');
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
