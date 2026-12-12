import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import type { Language } from './i18n';

// Port of static/trends.js: same axis, goal band, bars for integer counts and
// broken lines for gaps. Drawn at the container's pixel width so labels keep
// their CSS size on phones.
export type Series = {
  key: string; name: string; unit: string; integer: boolean; kind: string; scale?: number[];
  min: number; max: number; targetMin: number | null; targetMax: number | null;
  values: (number | null)[];
};

export const formatNumber = (value: number) => String(Number(value.toFixed(2))).replace('.', ',');
const hasTarget = (s: Series) => s.targetMin != null || s.targetMax != null;
const inTarget = (s: Series, v: number) => (s.targetMin == null || v >= s.targetMin) && (s.targetMax == null || v <= s.targetMax);

function axis(s: Series) {
  if (s.kind === 'scale' && s.scale && s.scale.length >= 2) {
    const ticks = s.scale.slice().sort((a, b) => a - b);
    return { low: ticks[0], top: ticks[ticks.length - 1], ticks };
  }
  const values = s.values.filter((v): v is number => v != null);
  const low = s.min;
  let high = Math.max(low + 1, ...values, s.targetMax ?? s.targetMin ?? low + 1);
  high = Math.min(s.max, low + (high - low) * 1.25);
  const rawStep = (high - low) / 4;
  const magnitude = 10 ** Math.floor(Math.log10(rawStep));
  const tickStep = [1, 2, 2.5, 5, 10].map((f) => f * magnitude).find((step) => step >= rawStep) ?? rawStep;
  const top = Math.max(low + tickStep, Math.ceil((high - low) / tickStep) * tickStep + low);
  const ticks: number[] = [];
  for (let tick = low; tick <= top + 1e-9; tick += tickStep) ticks.push(Number(tick.toFixed(6)));
  return { low, top, ticks };
}

const MONTHS = {
  fr: ['janv.', 'févr.', 'mars', 'avr.', 'mai', 'juin', 'juil.', 'août', 'sept.', 'oct.', 'nov.', 'déc.'],
  en: ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'],
};
export const shortDate = (iso: string, language: Language) => `${Number(iso.slice(8))} ${MONTHS[language][Number(iso.slice(5, 7)) - 1]}`;

export function Chart({ series, dates, label, language }: { series: Series; dates: string[]; label: string; language: Language }) {
  const ref = useRef<HTMLDivElement>(null);
  const [measured, setMeasured] = useState(0);
  useLayoutEffect(() => {
    const element = ref.current!;
    setMeasured(element.clientWidth);
    const observer = new ResizeObserver(([entry]) => setMeasured(Math.round(entry.contentRect.width)));
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  let svg: ReactNode = null;
  if (measured > 0 && dates.length > 1) {
    const width = Math.max(260, measured);
    const height = width < 520 ? 190 : 240;
    const margin = { top: 14, right: 12, bottom: 30, left: 36 };
    const plotWidth = width - margin.left - margin.right;
    const plotHeight = height - margin.top - margin.bottom;
    const { low, top, ticks } = axis(series);
    const count = dates.length;
    const x = (i: number) => margin.left + (i / (count - 1)) * plotWidth;
    const y = (v: number) => margin.top + plotHeight - ((Math.min(v, top) - low) / (top - low)) * plotHeight;
    const state = (v: number, kind: string) => (!hasTarget(series) ? `${kind}-neutral` : inTarget(series, v) ? `${kind}-goal` : `${kind}-outside`);
    const every = Math.max(1, Math.ceil(count / Math.floor(plotWidth / 64)));

    const marks: ReactNode[] = [];
    if (series.integer && series.kind !== 'scale') {
      const barWidth = Math.max(3, Math.min(18, (plotWidth / count) * 0.6));
      series.values.forEach((v, i) => {
        if (v == null) return;
        marks.push(<rect key={i} x={x(i) - barWidth / 2} y={y(v)} width={barWidth} height={Math.max(1, y(low) - y(v))} rx={3} className={state(v, 'bar')} />);
      });
    } else {
      const segments: string[] = [];
      let segment: string[] = [];
      series.values.forEach((v, i) => {
        if (v == null) {
          if (segment.length) segments.push(segment.join(' '));
          segment = [];
          return;
        }
        segment.push(`${segment.length ? 'L' : 'M'} ${x(i)} ${y(v)}`);
      });
      if (segment.length) segments.push(segment.join(' '));
      segments.forEach((d, i) => marks.push(<path key={`l${i}`} d={d} className="value-line" />));
      series.values.forEach((v, i) => {
        if (v != null) marks.push(<circle key={`p${i}`} cx={x(i)} cy={y(v)} r={width < 520 ? 3 : 4} className={state(v, 'point')} />);
      });
    }

    svg = (
      <svg viewBox={`0 0 ${width} ${height}`} width={width} height={height} aria-hidden="true">
        {hasTarget(series) && (() => {
          const bandTop = y(series.targetMax ?? top);
          return <rect x={margin.left} y={bandTop} width={plotWidth} height={y(series.targetMin ?? low) - bandTop} className="goal-band" />;
        })()}
        {ticks.map((tick) => (
          <g key={tick}>
            <line x1={margin.left} y1={y(tick)} x2={width - margin.right} y2={y(tick)} className="chart-grid" />
            <text x={margin.left - 8} y={y(tick) + 4} textAnchor="end" className="chart-label">{formatNumber(tick)}</text>
          </g>
        ))}
        {[series.targetMin, series.targetMax].map((target, i) => target == null ? null : (
          <line key={`t${i}`} x1={margin.left} y1={y(target)} x2={width - margin.right} y2={y(target)} className="goal-line" />
        ))}
        {dates.map((date, i) => {
          const last = i === count - 1;
          if (!last && ((count - 1 - i) % every !== 0 || count - 1 - i < every)) return null;
          return <text key={date} x={x(i)} y={height - 10} textAnchor={last ? 'end' : 'middle'} className="chart-label">{shortDate(date, language)}</text>;
        })}
        {marks}
      </svg>
    );
  }
  return <div ref={ref} className="chart" role="img" aria-label={label}>{svg}</div>;
}
