import { useEffect, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import {
    getGetVisitsQueryKey,
    postVisits,
    useGetVisits,
} from '../api/generated/system/system';
import type { PostVisits200 } from '../api/generated/model';

// Must match the JST (Asia/Tokyo) date used by backend/db/query/visit.sql.
const JST_OFFSET_MS = 9 * 60 * 60 * 1000;

function getTodaySessionKey(): string {
    const today = new Date(Date.now() + JST_OFFSET_MS).toISOString().slice(0, 10);
    return `hasVisited_${today}`;
}

function readVisitedToday(sessionKey: string): boolean {
            try {
                return sessionStorage.getItem(sessionKey) === 'true';
            } catch {
                return false;
            }
        }

function markVisitedToday(sessionKey: string): void {
            try {
                sessionStorage.setItem(sessionKey, 'true');
            } catch {
                // Ignore storage errors (e.g. private browsing / quota exceeded)
            }
        }

const visitPostByDay = new Map<string, Promise<PostVisits200>>();

    export function resetDailyVisitCounterState(): void {
        visitPostByDay.clear();
    }

    function recordVisitOnce(sessionKey: string): Promise<PostVisits200> {
        const existing = visitPostByDay.get(sessionKey);
        if (existing) {
            return existing;
        }

        const request = postVisits()
            .then((res) => {
                markVisitedToday(sessionKey);
                return res;
            })
            .catch((err) => {
                visitPostByDay.delete(sessionKey);
                throw err;
            });

        visitPostByDay.set(sessionKey, request);
        return request;
    }

    export const useDailyVisitCounter = (): number => {
        const queryClient = useQueryClient();
        const [{ sessionKey, hasVisitedOnMount }] = useState(() => {
            const key = getTodaySessionKey();
            return {
                sessionKey: key,
                hasVisitedOnMount: readVisitedToday(key),
            };
        });

        const { data } = useGetVisits({
            query: {
            enabled: hasVisitedOnMount,
        },
    });

    useEffect(() => {
            if (hasVisitedOnMount) return;

                    let cancelled = false;
                    recordVisitOnce(sessionKey)
                        .then((res) => {
                            if (!cancelled) {
                                queryClient.setQueryData(getGetVisitsQueryKey(), res);
                            }
                })
        .catch((err) => {
            if (!cancelled) {
                console.error('Failed to sync visit count', err);
            }
        });

    return () => {
        cancelled = true;
    };
}, [hasVisitedOnMount, queryClient, sessionKey]);

return data?.count ?? 0;
};
