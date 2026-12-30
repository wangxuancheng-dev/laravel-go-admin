import { ArrowDown, ArrowUp } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';

import { Card } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/skeleton';
import { useT } from '@/lib/i18n';

/** One UTC day of a series; the server's `daily.Point`. */
export type DayPoint = { day: string; value: number };

const HEIGHT = 160;
const PAD = { top: 8, right: 4, bottom: 20, left: 36 };

/**
 * A single-series chart of the last N days: bars for counts of things made,
 * an area for a continuous rate. Hovering shows the day and its value.
 */
export function TrendChart({ points, kind, label }: { points: DayPoint[]; kind: 'bar' | 'area'; label: string }) {
    const t = useT();
    const box = useRef<HTMLDivElement>(null);
    const [width, setWidth] = useState(0);
    const [hover, setHover] = useState<number | null>(null);

    useEffect(() => {
        const el = box.current;
        if (!el) return;
        setWidth(el.clientWidth);
        if (typeof ResizeObserver === 'undefined') return;
        const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width));
        observer.observe(el);
        return () => observer.disconnect();
    }, []);

    const max = niceMax(Math.max(0, ...points.map((point) => point.value)));
    const plotW = Math.max(0, width - PAD.left - PAD.right);
    const plotH = HEIGHT - PAD.top - PAD.bottom;
    const step = points.length > 0 ? plotW / points.length : 0;
    const y = (value: number) => PAD.top + plotH - (max > 0 ? (value / max) * plotH : 0);
    const cx = (index: number) => PAD.left + step * index + step / 2;
    // The points are counts, so half a unit is not a value to mark.
    const ticks = [0, max / 2, max].filter(Number.isInteger);
    const labelled = new Set([0, Math.floor((points.length - 1) / 2), points.length - 1]);
    const active = hover !== null ? points[hover] : undefined;

    function onMove(clientX: number) {
        const rect = box.current?.getBoundingClientRect();
        if (!rect || step === 0) return;
        const index = Math.floor((clientX - rect.left - PAD.left) / step);
        setHover(index >= 0 && index < points.length ? index : null);
    }

    return (
        <div ref={box} className="relative text-primary">
            {width > 0 ? (
                <svg
                    width={width}
                    height={HEIGHT}
                    role="img"
                    aria-label={label}
                    className="block touch-pan-y"
                    onPointerMove={(event) => onMove(event.clientX)}
                    onPointerLeave={() => setHover(null)}
                >
                    {ticks.map((tick) => (
                        <g key={tick}>
                            <line
                                x1={PAD.left}
                                x2={width - PAD.right}
                                y1={y(tick)}
                                y2={y(tick)}
                                className="stroke-zinc-100 dark:stroke-zinc-800"
                            />
                            <text
                                x={PAD.left - 6}
                                y={y(tick)}
                                textAnchor="end"
                                dominantBaseline="middle"
                                className="fill-zinc-400 text-[10px] tabular-nums dark:fill-zinc-500"
                            >
                                {compact(tick)}
                            </text>
                        </g>
                    ))}
                    {points.map((point, index) =>
                        labelled.has(index) ? (
                            <text
                                key={point.day}
                                x={cx(index)}
                                y={HEIGHT - 4}
                                textAnchor={index === 0 ? 'start' : index === points.length - 1 ? 'end' : 'middle'}
                                className="fill-zinc-400 text-[10px] tabular-nums dark:fill-zinc-500"
                            >
                                {point.day.slice(5)}
                            </text>
                        ) : null,
                    )}
                    {kind === 'bar' ? (
                        <Bars points={points} step={step} x0={PAD.left} y={y} base={PAD.top + plotH} hover={hover} />
                    ) : (
                        <Area points={points} cx={cx} y={y} base={PAD.top + plotH} />
                    )}
                    {active && hover !== null ? (
                        <g className="pointer-events-none">
                            {kind === 'area' ? (
                                <>
                                    <line
                                        x1={cx(hover)}
                                        x2={cx(hover)}
                                        y1={PAD.top}
                                        y2={PAD.top + plotH}
                                        className="stroke-zinc-300 dark:stroke-zinc-600"
                                    />
                                    <circle
                                        cx={cx(hover)}
                                        cy={y(active.value)}
                                        r={4}
                                        fill="currentColor"
                                        className="stroke-white dark:stroke-zinc-950"
                                        strokeWidth={2}
                                    />
                                </>
                            ) : null}
                        </g>
                    ) : null}
                </svg>
            ) : (
                <div style={{ height: HEIGHT }} />
            )}
            {active && hover !== null ? (
                <div
                    className="pointer-events-none absolute top-0 z-10 rounded-md border border-zinc-200 bg-white px-2 py-1 text-xs shadow-sm dark:border-zinc-700 dark:bg-zinc-900"
                    style={{
                        left: Math.min(Math.max(cx(hover) - 48, 0), Math.max(width - 96, 0)),
                    }}
                >
                    <div className="text-zinc-500 tabular-nums dark:text-zinc-400">{active.day}</div>
                    <div className="font-medium text-zinc-900 tabular-nums dark:text-zinc-50">
                        {active.value.toLocaleString()}
                    </div>
                </div>
            ) : null}
            <table className="sr-only">
                <caption>{label}</caption>
                <thead>
                    <tr>
                        <th>{t('Day (UTC)')}</th>
                        <th>{label}</th>
                    </tr>
                </thead>
                <tbody>
                    {points.map((point) => (
                        <tr key={point.day}>
                            <td>{point.day}</td>
                            <td>{point.value}</td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
}

function Bars({
    points,
    step,
    x0,
    y,
    base,
    hover,
}: {
    points: DayPoint[];
    step: number;
    x0: number;
    y: (value: number) => number;
    base: number;
    hover: number | null;
}) {
    const gap = Math.min(2, step / 4);
    const barW = Math.max(1, step - gap);
    return (
        <g>
            {points.map((point, index) => {
                const top = y(point.value);
                const h = base - top;
                if (h <= 0) return null;
                const x = x0 + step * index + gap / 2;
                const r = Math.min(4, barW / 2, h);
                return (
                    <path
                        key={point.day}
                        d={`M${x},${base}V${top + r}Q${x},${top} ${x + r},${top}H${x + barW - r}Q${x + barW},${top} ${x + barW},${top + r}V${base}Z`}
                        fill="currentColor"
                        opacity={hover === null || hover === index ? 1 : 0.45}
                    />
                );
            })}
        </g>
    );
}

function Area({
    points,
    cx,
    y,
    base,
}: {
    points: DayPoint[];
    cx: (index: number) => number;
    y: (value: number) => number;
    base: number;
}) {
    if (points.length === 0) return null;
    const line = points.map((point, index) => `${index === 0 ? 'M' : 'L'}${cx(index)},${y(point.value)}`).join('');
    const area = `${line}L${cx(points.length - 1)},${base}L${cx(0)},${base}Z`;
    return (
        <g>
            <path d={area} fill="currentColor" opacity={0.08} />
            <path d={line} fill="none" stroke="currentColor" strokeWidth={2} strokeLinejoin="round" />
        </g>
    );
}

/** The smallest 1/2/5 × 10ⁿ at or above value, so gridlines land on round numbers. */
export function niceMax(value: number): number {
    if (value <= 0) return 1;
    const magnitude = 10 ** Math.floor(Math.log10(value));
    for (const factor of [1, 2, 5, 10]) {
        if (factor * magnitude >= value) return factor * magnitude;
    }
    return 10 * magnitude;
}

function compact(value: number): string {
    return Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 }).format(value);
}

/** The last `days` days' total against the `days` before them; null change when there is nothing to compare. */
export function periodChange(points: DayPoint[], days: number) {
    const sum = (slice: DayPoint[]) => slice.reduce((total, point) => total + point.value, 0);
    const current = sum(points.slice(-days));
    const previous = points.length >= days * 2 ? sum(points.slice(-days * 2, -days)) : null;
    const change = previous ? (current - previous) / previous : null;
    return { current, previous, change };
}

/** A dashboard card holding one TrendChart, headed by its last-7-days total and change. */
export function TrendCard({
    title,
    points,
    kind,
    action,
}: {
    title: string;
    points: DayPoint[] | undefined;
    kind: 'bar' | 'area';
    action?: ReactNode;
}) {
    const t = useT();
    const summary = points ? periodChange(points, 7) : null;

    return (
        <Card className="space-y-3 p-4 shadow-none dark:bg-zinc-900">
            <div className="flex items-start justify-between gap-3">
                <div className="space-y-1">
                    <h2 className="text-sm font-medium text-zinc-500 dark:text-zinc-400">{title}</h2>
                    {summary ? (
                        <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
                            <span className="text-2xl font-semibold tracking-tight tabular-nums">
                                {summary.current.toLocaleString()}
                            </span>
                            <span className="text-xs text-zinc-500 dark:text-zinc-400">{t('Last 7 days')}</span>
                            {summary.change !== null ? <Change value={summary.change} /> : null}
                        </div>
                    ) : (
                        <Skeleton className="h-8 w-32" />
                    )}
                </div>
                {action}
            </div>
            {points ? (
                <TrendChart points={points} kind={kind} label={title} />
            ) : (
                <Skeleton style={{ height: HEIGHT }} className="w-full" />
            )}
        </Card>
    );
}

function Change({ value }: { value: number }) {
    const t = useT();
    const Icon = value >= 0 ? ArrowUp : ArrowDown;
    const pct = Math.abs(value * 100);
    return (
        <span
            className="inline-flex items-center gap-0.5 text-xs text-zinc-600 tabular-nums dark:text-zinc-300"
            title={t('Compared with the 7 days before')}
        >
            <Icon className="size-3" aria-hidden />
            {pct >= 10 ? Math.round(pct) : pct.toFixed(1)}%
            <span className="sr-only">{t('Compared with the 7 days before')}</span>
        </span>
    );
}
