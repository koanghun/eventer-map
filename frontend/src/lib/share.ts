const X_POST_INTENT_URL = 'https://x.com/intent/post';
const MAX_TITLE_LENGTH = 80;
const MAX_SHARED_ARTISTS = 3;
const SITE_HASHTAG = '#EventerMap';
// X는 CJK 문자를 2자로 세므로(280자 제한) 1위 이름 3개가 모두 길어도 넘지 않도록 이 길이로 자른다.
const MAX_RECAP_NAME_LENGTH = 16;

function truncate(text: string, max: number): string {
    return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}

/** 공유 링크: CloudFront `/e/*` → 미리보기 Lambda(OG/X Card 메타) → SPA `/?eventId=...` 로 리다이렉트. */
export function buildEventShareUrl(origin: string, eventId: string): string {
    return `${origin.replace(/\/+$/, '')}/e/${encodeURIComponent(eventId)}`;
}

/** 배포 빌드는 `REACT_APP_SITE_URL`(스택 Output `FrontendUrl`)을 써서 CloudFront 기본 주소로 접속해도 커스텀 도메인으로 공유한다. */
export function getShareOrigin(): string {
    return process.env.REACT_APP_SITE_URL || window.location.origin;
}

interface EventShareTextParts {
    title: string;
    dateTime?: string | null;
    venueName?: string | null;
    artistNames?: string[];
}

export function buildEventShareText({
    title,
    dateTime,
    venueName,
    artistNames = [],
}: EventShareTextParts): string {
    const trimmedTitle = truncate(title, MAX_TITLE_LENGTH);
    const artistTags = [...new Set(artistNames.map(toHashtag).filter((tag): tag is string => tag !== null))];
    const shownTags = artistTags.slice(0, MAX_SHARED_ARTISTS);
    const artistsLine =
        shownTags.length > 0
            ? `🎤 ${shownTags.join(' ')}${artistTags.length > MAX_SHARED_ARTISTS ? ' …' : ''}`
            : null;

    return [
        trimmedTitle,
        dateTime ? `📅 ${dateTime}` : null,
        venueName ? `📍 ${venueName}` : null,
        artistsLine,
        '',
        SITE_HASHTAG,
    ]
        .filter((line): line is string => line !== null)
        .join('\n');
}

interface RecapShareStat {
    /** 번역된 통계 문구 (예: 「가본 공연장 8곳」) */
    label: string;
    top?: string;
}

interface RecapShareTextParts {
    title: string;
    events: string;
    venues: RecapShareStat;
    regions: RecapShareStat;
    artists: RecapShareStat;
    /** 1위 앞에 붙는 라벨 (예: 「최다」) */
    topLabel: string;
}

/** 리캡 공유 문구: 제목과 항목별 통계 한 줄씩, 1위는 같은 줄 끝에 붙인다. 나머지 정보는 첨부 GIF가 보여준다. */
export function buildRecapShareText({ title, events, venues, regions, artists, topLabel }: RecapShareTextParts): string {
    const statLine = (emoji: string, { label, top }: RecapShareStat) =>
        top ? `${emoji} ${label} · ${topLabel} ${truncate(top, MAX_RECAP_NAME_LENGTH)}` : `${emoji} ${label}`;
    const artistTop = artists.top ? toHashtag(artists.top) ?? artists.top : undefined;
    return [
        title,
        `🎫 ${events}`,
        statLine('🏟️', venues),
        statLine('📍', regions),
        statLine('🎤', { ...artists, top: artistTop }),
        '',
        SITE_HASHTAG,
    ].join('\n');
}

/** X 해시태그는 문자·숫자·`_`만 인식하므로 공백·기호를 제거한다. 숫자만 남으면 태그가 되지 않아 제외한다. */
export function toHashtag(name: string): string | null {
    const body = name.replace(/[^\p{L}\p{N}\p{M}_]/gu, '');
    if (!body || /^\p{N}+$/u.test(body)) return null;
    return `#${body}`;
}

/** X Web Intent: 사용자가 브라우저에서 로그인한 X 계정의 작성 화면을 연다 (X API 호출/과금 없음). */
export function buildXPostIntentUrl(text: string, url: string): string {
    const params = new URLSearchParams({ text, url });
    return `${X_POST_INTENT_URL}?${params.toString()}`;
}
