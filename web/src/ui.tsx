import { useEffect, useMemo, useRef } from 'react';
import { AnimatePresence, motion, useReducedMotion } from 'motion/react';
import { type ScaleDirection } from './api';
import { display } from './measure';
import { text, useLanguage } from './i18n';

export const EASE_OUT = [0.23, 1, 0.32, 1] as const;

type Option = { value: string; label: string };

export function Segments({ name, label, options, value, onChange, large, none = true, direction = 'neutral' }: { name: string; label: string; options: Option[]; value: string; onChange: (v: string) => void; large?: boolean; none?: boolean; direction?: ScaleDirection }) {
  const { language } = useLanguage();
  const all = useMemo(() => (none ? [{ value: '', label: '–' }, ...options] : options), [options, none]);
  const meaning = direction === 'higher'
    ? text(language, 'Les valeurs élevées sont meilleures', 'Higher values are better')
    : direction === 'lower'
      ? text(language, 'Les valeurs basses sont meilleures', 'Lower values are better')
      : text(language, 'Échelle neutre', 'Neutral scale');
  const reduce = useReducedMotion();
  const selected = all.findIndex((o) => o.value === value);
  const toneOf = (index: number) => {
    const optionIndex = index - (none ? 1 : 0);
    if (direction === 'neutral' || all[index]?.value === '' || options.length < 2) return undefined;
    const raw = Math.round((optionIndex / (options.length - 1)) * 10);
    return direction === 'lower' ? 10 - raw : raw;
  };
  return (
    <div className={`px-segments${large ? ' px-rating' : ''}`} role="radiogroup" aria-label={`${label}. ${meaning}`} data-direction={direction}>
      {/* One persistent pill glides between cells, so its tint can cross-fade. */}
      {selected >= 0 && (
        <motion.span
          layout="position"
          aria-hidden="true"
          className="px-seg-pill"
          data-col={selected + 1}
          data-none={all[selected].value === '' || undefined}
          data-tone={toneOf(selected)}
          transition={reduce ? { duration: 0 } : { type: 'spring', duration: 0.32, bounce: 0.08 }}
        />
      )}
      {all.map((o) => (
        <label key={o.value}>
          <input type="radio" name={name} value={o.value} checked={value === o.value} onChange={() => onChange(o.value)} />
          <span className="px-seg-label">
            {o.value === '' ? <><span aria-hidden="true">–</span><span className="visually-hidden">{text(language, 'Sans valeur', 'No value')}</span></> : o.label}
          </span>
        </label>
      ))}
    </div>
  );
}

// Each new value rolls in from the direction it moved.
export function RollingValue({ value, placeholder, label }: { value: string; placeholder: string; label: string }) {
  const { language } = useLanguage();
  const previous = useRef(value);
  const dir = value !== '' && previous.current !== '' && Number(value) < Number(previous.current) ? -1 : 1;
  useEffect(() => { previous.current = value; }, [value]);
  const reduce = useReducedMotion();
  return (
    <span className="px-value" aria-label={`${label}: ${value === '' ? text(language, 'vide', 'empty') : display(value)}`} role="img">
      <AnimatePresence initial={false} custom={dir}>
        <motion.span
          key={value}
          className="px-value-text"
          data-placeholder={value === '' || undefined}
          custom={dir}
          initial={reduce ? false : { y: dir * 12, opacity: 0 }}
          animate={{ y: 0, opacity: 1 }}
          exit={reduce ? undefined : { y: -dir * 12, opacity: 0 }}
          transition={{ duration: 0.18, ease: EASE_OUT }}
        >
          {value === '' && placeholder !== '' ? display(placeholder) : display(value)}
        </motion.span>
      </AnimatePresence>
    </span>
  );
}

export const Minus = () => <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 12h12" /></svg>;
export const Plus = () => <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 6v12M6 12h12" /></svg>;
export const Pencil = () => <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m14.5 5.5 4 4M4 20l3.5-.75L19 7.75a1.75 1.75 0 0 0 0-2.5l-.25-.25a1.75 1.75 0 0 0-2.5 0L4.75 16.5 4 20Z" /></svg>;
