import { useId } from 'react';
import { cn } from '../../lib/utils';

interface UltraOrangeIconProps {
    className?: string;
    /** false면 꺾기 전(꺼진) 케미컬 라이트로 그린다 */
    lit?: boolean;
}

/** UO(울트라 오렌지) 케미컬 라이트 아이콘: 양끝 캡이 있는 가는 튜브, 꺾으면 주황색으로 빛남 */
export default function UltraOrangeIcon({ className, lit = true }: UltraOrangeIconProps) {
    const uid = useId().replace(/:/g, '');
    const haloId = `uo-halo-${uid}`;
    const bodyId = `uo-body-${uid}`;
    const blurId = `uo-blur-${uid}`;
    const capFill = lit ? '#E25A00' : '#F28C28';
    return (
        <svg viewBox="0 0 24 24" aria-hidden="true" className={cn('h-4 w-4 shrink-0 overflow-visible', className)}>
            <defs>
                <radialGradient id={haloId} cx="0.5" cy="0.5" r="0.5">
                    <stop offset="0" stopColor="#FFD27A" stopOpacity="1" />
                    <stop offset="0.45" stopColor="#FF9A1F" stopOpacity="0.55" />
                    <stop offset="1" stopColor="#FF7A00" stopOpacity="0" />
                </radialGradient>
                <linearGradient id={bodyId} x1="0" x2="1" y1="0" y2="0">
                    {lit ? (
                        <>
                            <stop offset="0" stopColor="#FF7300" />
                            <stop offset="0.35" stopColor="#FFB13B" />
                            <stop offset="0.5" stopColor="#FFE3A3" />
                            <stop offset="0.65" stopColor="#FFB13B" />
                            <stop offset="1" stopColor="#FF6A00" />
                        </>
                    ) : (
                        <>
                            <stop offset="0" stopColor="#F6D9B4" />
                            <stop offset="0.5" stopColor="#FFF6EA" />
                            <stop offset="1" stopColor="#F1CFA2" />
                        </>
                    )}
                </linearGradient>
                <filter id={blurId} x="-100%" y="-10%" width="300%" height="120%">
                    <feGaussianBlur stdDeviation="0.6" />
                </filter>
            </defs>
            <g transform="rotate(35 12 12)">
                {/* 빛 번짐 (켜졌을 때만) */}
                {lit && <ellipse cx="12" cy="12" rx="8.5" ry="13" fill={`url(#${haloId})`} />}
                {/* 튜브 */}
                <rect
                    x="9.3"
                    y="2.4"
                    width="5.4"
                    height="19.2"
                    rx="1.4"
                    fill={`url(#${bodyId})`}
                    stroke={lit ? '#D9530B' : '#D97706'}
                    strokeWidth={lit ? 0.5 : 0.8}
                />
                {lit ? (
                    // 하얗게 달아오른 발광 심지
                    <rect x="11.1" y="4" width="1.8" height="16" rx="0.9" fill="#FFFCF2" filter={`url(#${blurId})`} />
                ) : (
                    // 유리 튜브의 반사광
                    <rect x="10.4" y="4" width="0.9" height="16" rx="0.45" fill="#FFFFFF" opacity="0.85" />
                )}
                {/* 양끝 캡 */}
                <rect x="9.7" y="1" width="4.6" height="2.4" rx="0.9" fill={capFill} />
                <rect x="9.7" y="20.6" width="4.6" height="2.4" rx="0.9" fill={capFill} />
            </g>
        </svg>
    );
}
