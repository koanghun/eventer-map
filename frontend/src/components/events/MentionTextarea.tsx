import { useId, useRef, useState, type ComponentProps, type KeyboardEvent } from 'react';
import { flushSync } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { useMascotProfile } from '../../hooks/useMascot';
import { findMention, suggestMentions, type MentionCandidate } from '../../lib/mention';
import { botNameClassName } from '../../lib/userLevel';
import { cn } from '../../lib/utils';
import UserAvatar from '../common/UserAvatar';
import { Popover, PopoverAnchor, PopoverContent } from '../ui/popover';
import { Textarea } from '../ui/textarea';

interface MentionTextareaProps extends Omit<ComponentProps<'textarea'>, 'value' | 'onChange' | 'onSelect' | 'ref'> {
    value: string;
    onValueChange: (value: string) => void;
    candidates: MentionCandidate[];
}

/** @닉네임 자동완성이 붙은 입력창. 후보는 화면에 이미 불러온 사람과 마스코트뿐이라 검색 요청이 없다. */
export default function MentionTextarea({ value, onValueChange, candidates, onKeyDown, ...props }: MentionTextareaProps) {
    const { t } = useTranslation();
    const listId = useId();
    const textareaRef = useRef<HTMLTextAreaElement>(null);
    const mascot = useMascotProfile();
    // 마지막으로 입력한 위치. 부모가 본문을 바꾸거나(전송, 답하기 버튼) 캐럿만 옮기면 더는 멘션을 입력하는 중이 아니다
    const [cursor, setCursor] = useState<{ text: string; caret: number } | null>(null);
    const [dismissedStart, setDismissedStart] = useState<number | null>(null);
    const [movedIndex, setMovedIndex] = useState<number | null>(null);

    const mention = cursor?.text === value ? findMention(value, cursor.caret) : null;
    const { items, hasMatch } = mention && mention.start !== dismissedStart
        ? suggestMentions(
            mention.query,
            candidates,
            mascot && { name: mascot.displayName, imageUrl: mascot.profileImageUrl, isBot: true },
        )
        : { items: [], hasMatch: false };
    const isOpen = items.length > 0 && !props.disabled;
    // 맞는 후보가 없으면 아무것도 고르지 않아 Enter가 줄바꿈으로 남는다
    const activeIndex = movedIndex !== null && movedIndex < items.length ? movedIndex : hasMatch ? 0 : -1;

    const insert = (name: string) => {
        const textarea = textareaRef.current;
        if (!textarea || !mention || !cursor) return;
        const head = `${value.slice(0, mention.start)}${name} `;
        // 닉네임 중간을 고치던 중이면 남은 뒷부분까지 바꾼다. 이어 쓴 본문은 지우지 않는다
        const end = value.startsWith(name, mention.start) ? mention.start + name.length : cursor.caret;
        const next = head + value.slice(end).replace(/^ /, '');
        flushSync(() => {
            onValueChange(next);
            setCursor({ text: next, caret: head.length });
            setMovedIndex(null);
        });
        textarea.focus();
        textarea.setSelectionRange(head.length, head.length);
    };

    const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
        const isComposing = e.nativeEvent.isComposing || e.keyCode === 229;
        if (isOpen && !isComposing && !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey) {
            if (e.key === 'ArrowDown') {
                e.preventDefault();
                setMovedIndex((activeIndex + 1) % items.length);
                return;
            }
            if (e.key === 'ArrowUp') {
                e.preventDefault();
                setMovedIndex(activeIndex <= 0 ? items.length - 1 : activeIndex - 1);
                return;
            }
            if ((e.key === 'Enter' || e.key === 'Tab') && activeIndex >= 0) {
                e.preventDefault();
                insert(items[activeIndex].name);
                return;
            }
        }
        onKeyDown?.(e);
    };

    return (
        <Popover open={isOpen} onOpenChange={(open) => !open && setDismissedStart(mention?.start ?? null)}>
            <PopoverAnchor asChild>
                <Textarea
                    {...props}
                    ref={textareaRef}
                    value={value}
                    onChange={(e) => {
                        const { value: text, selectionStart: caret } = e.target;
                        onValueChange(text);
                        setCursor({ text, caret });
                        setMovedIndex(null);
                        if (!findMention(text, caret)?.query) setDismissedStart(null);
                    }}
                    onSelect={(e) => {
                        const { selectionStart, selectionEnd } = e.currentTarget;
                        setCursor((prev) => (prev?.caret === selectionStart && selectionStart === selectionEnd ? prev : null));
                    }}
                    onKeyDown={handleKeyDown}
                    aria-autocomplete="list"
                    aria-haspopup="listbox"
                    aria-controls={isOpen ? listId : undefined}
                    aria-activedescendant={isOpen && activeIndex >= 0 ? `${listId}-${activeIndex}` : undefined}
                />
            </PopoverAnchor>
            <PopoverContent
                id={listId}
                role="listbox"
                aria-label={t('eventDetail.thread.reply.mentionSuggestions', 'People to mention')}
                side="top"
                align="start"
                className="w-64 p-1"
                onOpenAutoFocus={(e) => e.preventDefault()}
                onCloseAutoFocus={(e) => e.preventDefault()}
                onInteractOutside={(e) => {
                    if (e.target === textareaRef.current) e.preventDefault();
                }}
            >
                {items.map((item, index) => (
                    <div
                        key={item.name}
                        id={`${listId}-${index}`}
                        role="option"
                        aria-selected={index === activeIndex}
                        // 입력창의 포커스와 모바일 키보드를 유지한다
                        onMouseDown={(e) => e.preventDefault()}
                        onClick={() => insert(item.name)}
                        className={cn(
                            'flex cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm hover:bg-accent',
                            index === activeIndex && 'bg-accent',
                        )}
                    >
                        <UserAvatar name={item.name} imageUrl={item.imageUrl} isBot={item.isBot} className="h-6 w-6 text-xs" />
                        <span className={cn('min-w-0 truncate font-medium', item.isBot && botNameClassName)}>{item.name}</span>
                    </div>
                ))}
            </PopoverContent>
        </Popover>
    );
}
