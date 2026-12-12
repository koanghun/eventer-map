// 레벨 구간별 마크 색상. 레벨 산정 자체는 서버(service.LevelForExperience)가 담당합니다.
export type LevelTier = 'bronze' | 'green' | 'blue' | 'purple' | 'orange' | 'red';

export function levelTier(level: number): LevelTier {
    if (level >= 50) return 'red';
    if (level >= 30) return 'orange';
    if (level >= 20) return 'purple';
    if (level >= 10) return 'blue';
    if (level >= 5) return 'green';
    return 'bronze';
}

export const levelTierClassName: Record<LevelTier, string> = {
    bronze: 'bg-zinc-500/15 text-zinc-600 border-zinc-500/30 dark:text-zinc-300',
    green: 'bg-emerald-500/15 text-emerald-700 border-emerald-500/30 dark:text-emerald-300',
    blue: 'bg-sky-500/15 text-sky-700 border-sky-500/30 dark:text-sky-300',
    purple: 'bg-violet-500/15 text-violet-700 border-violet-500/30 dark:text-violet-300',
    orange: 'bg-orange-500/15 text-orange-700 border-orange-500/30 dark:text-orange-300',
    red: 'bg-red-500/15 text-red-700 border-red-500/30 dark:text-red-300',
};

// 현재 레벨 구간에서의 진행률 (0–100)
export function levelProgressPercent(experience: number, current: number, next: number): number {
    if (next <= current) return 100;
    return Math.min(100, Math.max(0, Math.round(((experience - current) / (next - current)) * 100)));
}

/** AI 마스코트 봇의 닉네임 (아이콘의 리본 핑크 → 브랜드 주황) */
export const botNameClassName =
    'bg-gradient-to-r from-pink-700 to-orange-700 bg-clip-text text-transparent dark:from-pink-300 dark:to-orange-300';
