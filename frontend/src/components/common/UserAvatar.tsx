import { useState } from 'react';
import { cn, getSafeImageUrl } from '../../lib/utils';

interface UserAvatarProps {
    name?: string | null;
    imageUrl?: string | null;
    /** AI 마스코트 봇은 핑크 테두리와 리본으로 꾸밉니다. */
    isBot?: boolean;
    className?: string;
}

/** Round profile picture; falls back to the name's first letter when there is no usable image. */
export default function UserAvatar({ name, imageUrl, isBot = false, className }: UserAvatarProps) {
    const src = getSafeImageUrl(imageUrl);
    const [failedSrc, setFailedSrc] = useState<string | null>(null);
    const initial = (name?.trim()[0] || '?').toUpperCase();

    const avatar = (
        <span
            className={cn(
                'inline-flex items-center justify-center shrink-0 overflow-hidden rounded-full bg-primary/10 text-primary font-bold select-none',
                isBot ? 'w-full h-full bg-card' : className,
            )}
            aria-hidden="true"
        >
            {src && failedSrc !== src ? (
                <img
                    src={src}
                    alt=""
                    loading="lazy"
                    decoding="async"
                    referrerPolicy="no-referrer"
                    className="w-full h-full object-cover"
                    onError={() => setFailedSrc(src)}
                />
            ) : (
                initial
            )}
        </span>
    );
    if (!isBot) return avatar;

    return (
        <span
            data-testid="bot-avatar"
            className={cn('relative inline-flex shrink-0 rounded-full bg-gradient-to-br from-pink-400 to-amber-300 p-0.5', className)}
            aria-hidden="true"
        >
            {avatar}
            <svg viewBox="0 0 28 20" className="absolute -top-[8%] -right-[12%] w-1/2 rotate-[20deg]">
                <g fill="#ff5c7f" stroke="#5b2b1c" strokeWidth="2" strokeLinejoin="round">
                    <path d="M14 10C10 4 5 1 3 3s-2 12 0 14 7-1 11-7Z" />
                    <path d="M14 10c4-6 9-9 11-7s2 12 0 14-7-1-11-7Z" />
                    <circle cx="14" cy="10" r="3" fill="#ff9db0" />
                </g>
            </svg>
        </span>
    );
}
