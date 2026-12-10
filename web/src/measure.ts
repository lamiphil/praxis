import type { Measurement } from './api';

// Empty strings mean "no value"; the server formats every number.
export const optional = (raw: string) => (raw === '' ? null : Number(raw));

export const display = (value: string) => (value === '' ? '–' : value.replace('.', ','));

export function stateOf(m: Measurement, value: string) {
  if (value === '') return 'missing';
  const v = Number(value);
  const min = optional(m.targetMin);
  const max = optional(m.targetMax);
  if (m.isScale || (min === null && max === null)) return 'recorded';
  return (min === null || v >= min) && (max === null || v <= max) ? 'goal' : 'outside';
}

// First tap on an empty value starts in the target zone, else from the default,
// else from the lower bound. Empty bounds mean the server defaults (0, no max).
export function stepValue(m: Measurement, value: string, direction: number) {
  const step = Number(m.step);
  let raw: number;
  if (value === '') {
    const min = optional(m.targetMin);
    const max = optional(m.targetMax);
    const def = optional(m.default);
    if (min !== null && max !== null) raw = (min + max) / 2;
    else if (def !== null) raw = def + direction * step;
    else raw = direction > 0 ? (optional(m.min) ?? 0) + step : (optional(m.min) ?? 0);
  } else raw = Number(value) + direction * step;
  const snapped = Math.round(raw / step) * step;
  return String(Number(Math.min(optional(m.max) ?? Infinity, Math.max(optional(m.min) ?? 0, snapped)).toFixed(6)));
}
