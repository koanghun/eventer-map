// Renders the recap tour as an animated GIF on a self-drawn map (Natural Earth outlines).
// Google Maps imagery must not be captured or exported, so it is never used here.
import { GIFEncoder, applyPalette, quantize } from 'gifenc';
import { JAPAN_REGION_RINGS } from './japanOutline';
import { type TourPoint, tourPath, visitedCount } from './recapTour';

export interface RecapGifStop {
    lat: number;
    lng: number;
    dateLabel: string;
    title: string;
    venueName?: string;
}

export interface RecapGifContent {
    title: string;
    statsLine: string;
    brand: string;
    avatarInitial: string;
    stops: RecapGifStop[];
}

export const GIF_WIDTH = 480;
export const GIF_HEIGHT = 540;
const HEADER_HEIGHT = 72;
const FOOTER_HEIGHT = 108;
const MAP_PADDING = 16;
const MAP_TOP = HEADER_HEIGHT;
const MAP_HEIGHT = GIF_HEIGHT - HEADER_HEIGHT - FOOTER_HEIGHT;
const FRAME_DELAY_MS = 80;
const FINAL_HOLD_MS = 3000;
const FRAME_BUDGET = 150;
// 정류장당 최소 2프레임(이동 1 + 머묾 1)이므로 이 수를 넘으면 균등 샘플링한다.
export const MAX_GIF_STOPS = FRAME_BUDGET / 2;
// 방문지가 한 곳이거나 몰려 있어도 이동이 보이도록 방문 범위에 맞추되, 최소 약 40km는 보여준다.
const MIN_LAT_SPAN = 0.35;
const SPAN_PADDING = 1.3;

const COLORS = {
    background: '#0b1220',
    sea: '#123a5e',
    land: '#2e3440',
    coast: '#4b5563',
    primary: '#f97316',
    text: '#f8fafc',
    muted: '#94a3b8',
    white: '#ffffff',
};
const FONT = 'system-ui, -apple-system, "Hiragino Sans", "Noto Sans JP", "Noto Sans KR", sans-serif';

export interface Viewport {
    minLng: number;
    maxLat: number;
    lngScale: number;
    latScale: number;
}

const RING_BOUNDS = JAPAN_REGION_RINGS.map((ring) => {
    let minLng = Infinity, maxLng = -Infinity, minLat = Infinity, maxLat = -Infinity;
    for (let i = 0; i < ring.length; i += 2) {
        minLng = Math.min(minLng, ring[i]);
        maxLng = Math.max(maxLng, ring[i]);
        minLat = Math.min(minLat, ring[i + 1]);
        maxLat = Math.max(maxLat, ring[i + 1]);
    }
    return { minLng, maxLng, minLat, maxLat };
});

/** 지도 영역과 겹치는 해안선만 남긴다 (매 프레임 그리는 점 수를 줄인다). */
function visibleRings(v: Viewport): number[][] {
    const maxLng = v.minLng + GIF_WIDTH / v.lngScale;
    const minLat = v.maxLat - (MAP_HEIGHT + MAP_PADDING) / v.latScale;
    return JAPAN_REGION_RINGS.filter((_, i) => {
        const b = RING_BOUNDS[i];
        return b.maxLng >= v.minLng && b.minLng <= maxLng && b.maxLat >= minLat && b.minLat <= v.maxLat;
    });
}

/** 방문지 전체가 지도 영역에 들어오도록 등장방형 투영 범위를 정한다 (경도는 cos(위도)로 보정). */
export function computeViewport(stops: { lat: number; lng: number }[]): Viewport {
    const lats = stops.map((s) => s.lat);
    const lngs = stops.map((s) => s.lng);
    const midLat = (Math.min(...lats) + Math.max(...lats)) / 2;
    const midLng = (Math.min(...lngs) + Math.max(...lngs)) / 2;
    const cos = Math.cos((midLat * Math.PI) / 180);

    const width = GIF_WIDTH - MAP_PADDING * 2;
    const height = MAP_HEIGHT - MAP_PADDING * 2;
    const latSpan = Math.max(MIN_LAT_SPAN, (Math.max(...lats) - Math.min(...lats)) * SPAN_PADDING);
    const lngSpan = Math.max((Math.max(...lngs) - Math.min(...lngs)) * SPAN_PADDING, (latSpan * width) / height / cos);
    const fittedLatSpan = Math.max(latSpan, (lngSpan * cos * height) / width);
    const scale = Math.min(width / (lngSpan * cos), height / fittedLatSpan);

    return {
        minLng: midLng - width / 2 / (scale * cos),
        maxLat: midLat + height / 2 / scale,
        lngScale: scale * cos,
        latScale: scale,
    };
}

function project(v: Viewport, lat: number, lng: number): [number, number] {
    return [MAP_PADDING + (lng - v.minLng) * v.lngScale, MAP_TOP + MAP_PADDING + (v.maxLat - lat) * v.latScale];
}

/**
 * 정류장 수에 따라 정류장당 프레임(이동·머묾)을 나눈다. 머묾은 최소 1프레임이라 모든 장소가 보이며,
 * stopCount ≤ MAX_GIF_STOPS이면 전체 프레임 수가 FRAME_BUDGET을 넘지 않는다.
 */
export function planFrames(stopCount: number): { travel: number; dwell: number } {
    const perStop = Math.max(2, Math.min(10, Math.floor(FRAME_BUDGET / Math.max(1, stopCount))));
    const dwell = Math.max(1, Math.floor(perStop * 0.4));
    return { travel: perStop - dwell, dwell };
}

/** GIF에 그릴 정류장 인덱스. max를 넘으면 첫·마지막 정류장을 포함해 균등하게 고른다. */
export function sampleStopIndices(count: number, max: number): number[] {
    if (count <= max) return Array.from({ length: count }, (_, i) => i);
    return Array.from({ length: max }, (_, i) => Math.round((i * (count - 1)) / (max - 1)));
}

function fitText(ctx: CanvasRenderingContext2D, text: string, maxWidth: number): string {
    if (ctx.measureText(text).width <= maxWidth) return text;
    let end = text.length;
    while (end > 0 && ctx.measureText(`${text.slice(0, end)}…`).width > maxWidth) end--;
    return `${text.slice(0, end)}…`;
}

function drawFrame(
    ctx: CanvasRenderingContext2D,
    content: RecapGifContent,
    v: Viewport,
    rings: number[][],
    points: TourPoint[],
    stopIndices: number[],
    step: number,
    progress: number
) {
    ctx.fillStyle = COLORS.background;
    ctx.fillRect(0, 0, GIF_WIDTH, GIF_HEIGHT);

    ctx.fillStyle = COLORS.text;
    ctx.font = `700 22px ${FONT}`;
    ctx.fillText(fitText(ctx, content.title, GIF_WIDTH - 40), 20, 34);
    ctx.fillStyle = COLORS.muted;
    ctx.font = `500 13px ${FONT}`;
    ctx.fillText(fitText(ctx, content.statsLine, GIF_WIDTH - 40), 20, 58);

    ctx.save();
    ctx.beginPath();
    ctx.rect(0, MAP_TOP, GIF_WIDTH, MAP_HEIGHT);
    ctx.clip();
    ctx.fillStyle = COLORS.sea;
    ctx.fillRect(0, MAP_TOP, GIF_WIDTH, MAP_HEIGHT);
    ctx.fillStyle = COLORS.land;
    ctx.strokeStyle = COLORS.coast;
    ctx.lineWidth = 1;
    for (const ring of rings) {
        ctx.beginPath();
        for (let i = 0; i < ring.length; i += 2) {
            const [x, y] = project(v, ring[i + 1], ring[i]);
            if (i === 0) ctx.moveTo(x, y);
            else ctx.lineTo(x, y);
        }
        ctx.closePath();
        ctx.fill();
        ctx.stroke();
    }

    const path = tourPath(points, step, progress);
    const avatar = path[path.length - 1];

    ctx.strokeStyle = COLORS.primary;
    ctx.lineWidth = 3;
    ctx.lineJoin = 'round';
    ctx.beginPath();
    path.forEach(([x, y], i) => (i === 0 ? ctx.moveTo(x, y) : ctx.lineTo(x, y)));
    ctx.stroke();

    ctx.fillStyle = COLORS.primary;
    ctx.strokeStyle = COLORS.white;
    ctx.lineWidth = 1.5;
    for (const [x, y] of points.slice(0, visitedCount(step, progress))) {
        ctx.beginPath();
        ctx.arc(x, y, 5, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
    }

    ctx.lineWidth = 3;
    ctx.beginPath();
    ctx.arc(avatar[0], avatar[1], 14, 0, Math.PI * 2);
    ctx.fill();
    ctx.stroke();
    ctx.fillStyle = COLORS.white;
    ctx.font = `700 14px ${FONT}`;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(content.avatarInitial, avatar[0], avatar[1] + 1);
    ctx.textAlign = 'left';
    ctx.textBaseline = 'alphabetic';
    ctx.restore();

    const stopIndex = stopIndices[step];
    const stop = content.stops[stopIndex];
    const footerTop = MAP_TOP + MAP_HEIGHT;
    ctx.fillStyle = COLORS.primary;
    ctx.font = `700 13px ${FONT}`;
    ctx.fillText(`${stop.dateLabel}   ${stopIndex + 1} / ${content.stops.length}`, 20, footerTop + 26);
    ctx.fillStyle = COLORS.text;
    ctx.font = `700 16px ${FONT}`;
    ctx.fillText(fitText(ctx, stop.title, GIF_WIDTH - 40), 20, footerTop + 50);
    if (stop.venueName) {
        ctx.fillStyle = COLORS.muted;
        ctx.font = `500 13px ${FONT}`;
        ctx.fillText(fitText(ctx, stop.venueName, GIF_WIDTH - 40), 20, footerTop + 72);
    }
    ctx.fillStyle = COLORS.muted;
    ctx.font = `600 12px ${FONT}`;
    ctx.textAlign = 'right';
    ctx.fillText(content.brand, GIF_WIDTH - 20, GIF_HEIGHT - 12);
    ctx.textAlign = 'left';
}

const nextTask = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

export async function renderRecapGif(content: RecapGifContent): Promise<Blob> {
    if (content.stops.length === 0) throw new Error('no stops to render');
    const canvas = document.createElement('canvas');
    canvas.width = GIF_WIDTH;
    canvas.height = GIF_HEIGHT;
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    if (!ctx) throw new Error('canvas 2d context unavailable');

    const viewport = computeViewport(content.stops);
    const rings = visibleRings(viewport);
    const stopIndices = sampleStopIndices(content.stops.length, MAX_GIF_STOPS);
    const points = stopIndices.map((i): TourPoint => project(viewport, content.stops[i].lat, content.stops[i].lng));
    const { travel, dwell } = planFrames(points.length);

    const frames: { step: number; progress: number; delay: number }[] = [];
    points.forEach((_, step) => {
        if (step > 0) {
            for (let f = 1; f < travel; f++) frames.push({ step, progress: f / travel, delay: FRAME_DELAY_MS });
        }
        // 도착 프레임부터 머묾으로 센다 (첫 정류장은 이동 없이 머묾만).
        const stay = step > 0 ? dwell + 1 : dwell;
        for (let f = 0; f < stay; f++) frames.push({ step, progress: 1, delay: FRAME_DELAY_MS });
    });
    frames[frames.length - 1].delay = FINAL_HOLD_MS;

    // 마지막 프레임에 모든 색(경로·점·텍스트)이 담기므로 그 팔레트를 전 프레임에 공유한다.
    drawFrame(ctx, content, viewport, rings, points, stopIndices, points.length - 1, 1);
    const palette = quantize(ctx.getImageData(0, 0, GIF_WIDTH, GIF_HEIGHT).data, 128);

    const gif = GIFEncoder();
    for (let i = 0; i < frames.length; i++) {
        const frame = frames[i];
        drawFrame(ctx, content, viewport, rings, points, stopIndices, frame.step, frame.progress);
        const index = applyPalette(ctx.getImageData(0, 0, GIF_WIDTH, GIF_HEIGHT).data, palette);
        gif.writeFrame(index, GIF_WIDTH, GIF_HEIGHT, { palette, delay: frame.delay });
        if (i % 8 === 7) await nextTask();
    }
    gif.finish();
    return new Blob([gif.bytes()], { type: 'image/gif' });
}
