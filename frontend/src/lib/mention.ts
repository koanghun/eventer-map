import type { EventThreadAuthor } from '../api/generated/model';

export interface MentionCandidate {
    name: string;
    imageUrl?: string | null;
    isBot?: boolean;
}

interface Post {
    author?: EventThreadAuthor | null;
    isMine: boolean;
}

const MAX_USER_SUGGESTIONS = 5;

/** 글 작성자를 멘션 후보로 바꾼다. 나 자신과, 서버가 멘션으로 인식하지 못하는 공백 닉네임은 뺀다. */
export function mentionCandidatesFrom(posts: Post[]): MentionCandidate[] {
    return posts.flatMap(({ author, isMine }) =>
        author && !isMine && !/[\s@＠]/.test(author.displayName)
            ? [{ name: author.displayName, imageUrl: author.profileImageUrl, isBot: author.isBot }]
            : [],
    );
}

/** 캐럿 바로 앞에서 입력 중인 멘션. start는 @ 다음 위치. 판정 기준은 백엔드 mentionCandidates와 같다. */
export function findMention(text: string, caret: number): { start: number; query: string } | null {
    const match = /(?:^|[^\p{L}\p{Nd}])[@＠]([^\s@＠]{0,30})$/u.exec(text.slice(0, caret));
    return match && { start: caret - match[1].length, query: match[1] };
}

// 전각·반각, 대소문자, 히라가나·가타카나(변환 전 입력)를 구분하지 않는다.
// NFKD는 한글을 자모로 풀어 조합 중인 글자(김처 → 김철수)도 앞부분으로 일치시킨다
const fold = (s: string, form: 'NFKC' | 'NFKD' = 'NFKD') =>
    s.normalize(form).toLowerCase().replace(/[ぁ-ゖ]/g, (c) => String.fromCharCode(c.charCodeAt(0) + 0x60));

/** 검색어에 맞는 후보(앞부분 일치 우선) 뒤에 마스코트를 항상 붙인다. */
export function suggestMentions(query: string, candidates: MentionCandidate[], mascot?: MentionCandidate) {
    const q = fold(query);
    const users = [...new Map(candidates.filter((c) => c.name !== mascot?.name).map((c) => [c.name, c])).values()];
    const position = (c: MentionCandidate) => fold(c.name).indexOf(q);
    const matched = users
        .filter((c) => position(c) >= 0)
        .sort((a, b) => Number(position(a) > 0) - Number(position(b) > 0))
        .slice(0, MAX_USER_SUGGESTIONS);
    const mascotMatches = !!mascot && position(mascot) >= 0;
    const hasMatch = matched.length > 0 || mascotMatches;

    // 닉네임을 다 쓰고 띄어쓰기 없이 본문을 이어 쓰는 중이면 닫는다 (@イベマちゃんこんにちは)
    const everyone = mascot ? [...users, mascot] : users;
    if (!hasMatch && everyone.some((c) => fold(query, 'NFKC').startsWith(fold(c.name, 'NFKC')))) return { items: [], hasMatch };

    return { items: mascot ? [...matched, mascot] : matched, hasMatch };
}
