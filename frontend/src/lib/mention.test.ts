import { findMention, mentionCandidatesFrom, suggestMentions } from './mention';

const author = (displayName: string) => ({ id: displayName, displayName, level: 1, isAdmin: false, isBot: false });
const mascot = { name: 'イベマちゃん', isBot: true };
const names = (query: string, users: string[]) =>
    suggestMentions(query, users.map((name) => ({ name })), mascot).items.map((i) => i.name);

describe('findMention', () => {
    it.each([
        ['@', { start: 1, query: '' }],
        ['hi @al', { start: 4, query: 'al' }],
        ['＠イベ', { start: 1, query: 'イベ' }],
        ['、@김', { start: 2, query: '김' }],
        ['foo@bar', null],
        ['@al ', null],
        ['plain', null],
    ])('%s', (text, want) => expect(findMention(text, text.length)).toEqual(want));

    it('looks only at the text before the caret', () => {
        expect(findMention('@alice bye', 3)).toEqual({ start: 1, query: 'al' });
    });
});

it('drops my own posts, deleted users and nicknames with spaces', () => {
    const posts = [
        { author: author('alice'), isMine: false },
        { author: author('me'), isMine: true },
        { author: null, isMine: false },
        { author: author('has space'), isMine: false },
    ];
    expect(mentionCandidatesFrom(posts).map((c) => c.name)).toEqual(['alice']);
});

describe('suggestMentions', () => {
    it('always keeps the mascot, once and last', () => {
        expect(names('', ['イベマちゃん', 'alice', 'alice'])).toEqual(['alice', 'イベマちゃん']);
        expect(names('zzz', ['alice'])).toEqual(['イベマちゃん']);
        expect(names('', ['a1', 'a2', 'a3', 'a4', 'a5', 'a6'])).toEqual(['a1', 'a2', 'a3', 'a4', 'a5', 'イベマちゃん']);
    });

    it('ranks prefix matches first and ignores case and kana type', () => {
        expect(names('AL', ['coral', 'alice'])).toEqual(['alice', 'coral', 'イベマちゃん']);
        expect(suggestMentions('いべま', [], mascot).hasMatch).toBe(true);
    });

    it('matches Korean syllables that are still being composed', () => {
        for (const query of ['ㄱ', '기', '김', '김ㅊ', '김처', '김철']) {
            expect(names(query, ['김철수'])).toEqual(['김철수', 'イベマちゃん']);
        }
    });

    it('closes once the text runs past a complete nickname', () => {
        expect(names('イベマちゃんこんにちは', ['alice'])).toEqual([]);
    });
});
