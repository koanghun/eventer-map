const X_POST_INTENT_URL = 'https://x.com/intent/post';
const MAX_TITLE_LENGTH = 80;
const MAX_SHARED_ARTISTS = 3;

/** 공유 링크: CloudFront `/e/*` → 미리보기 Lambda(OG/X Card 메타) → SPA `/?eventId=...` 로 리다이렉트. */
export function buildEventShareUrl(origin: string, eventId: string): string {
    return `${origin}/e/${encodeURIComponent(eventId)}`;
}

interface EventShareTextParts {
    title: string;
    dateTime?: string | null;
    venueName?: string | null;
    artistNames?: string[];
    sourceLine: string;
}

export function buildEventShareText({
    title,
    dateTime,
    venueName,
    artistNames = [],
    sourceLine,
}: EventShareTextParts): string {
    const trimmedTitle =
        title.length > MAX_TITLE_LENGTH ? `${title.slice(0, MAX_TITLE_LENGTH - 1)}…` : title;
    const shownArtists = artistNames.slice(0, MAX_SHARED_ARTISTS);
    const artistsLine =
        shownArtists.length > 0
            ? `🎤 ${shownArtists.join(', ')}${artistNames.length > MAX_SHARED_ARTISTS ? ' …' : ''}`
            : null;

    return [
        trimmedTitle,
        dateTime ? `📅 ${dateTime}` : null,
        venueName ? `📍 ${venueName}` : null,
        artistsLine,
        '',
        sourceLine,
    ]
        .filter((line): line is string => line !== null)
        .join('\n');
}

/** X Web Intent: 사용자가 브라우저에서 로그인한 X 계정의 작성 화면을 연다 (X API 호출/과금 없음). */
export function buildXPostIntentUrl(text: string, url: string): string {
    const params = new URLSearchParams({ text, url });
    return `${X_POST_INTENT_URL}?${params.toString()}`;
}
