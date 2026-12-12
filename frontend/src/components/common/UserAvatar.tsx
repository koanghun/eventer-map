import { useState } from 'react';
import { cn, getSafeImageUrl } from '../../lib/utils';

interface UserAvatarProps {
    name?: string | null;
    imageUrl?: string | null;
    className?: string;
}

/** Round profile picture; falls back to the name's first letter when there is no usable image. */
export default function UserAvatar({ name, imageUrl, className }: UserAvatarProps) {
    const src = getSafeImageUrl(imageUrl);
    const [failedSrc, setFailedSrc] = useState<string | null>(null);
    const initial = (name?.trim()[0] || '?').toUpperCase();

    return (
        <span
            className={cn(
                'inline-flex items-center justify-center shrink-0 overflow-hidden rounded-full bg-primary/10 text-primary font-bold select-none',
                className,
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
}
