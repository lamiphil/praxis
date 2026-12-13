import { useEffect, useMemo, useRef } from 'react';
import { AnimatePresence, motion, useReducedMotion } from 'motion/react';
import { display } from './measure';
import { text, useLanguage } from './i18n';

export const EASE_OUT = [0.23, 1, 0.32, 1] as const;

type Option = { value: string; label: string };

export function Segments({ name, label, options, value, onChange, large, none = true }: { name: string; label: string; options: Option[]; value: string; onChange: (v: string) => void; large?: boolean; none?: boolean }) {
  const { language } = useLanguage();
  const all = useMemo(() => (none ? [{ value: '', label: '–' }, ...options] : options), [options, none]);
  return (
    <div className={`px-segments${large ? ' px-rating' : ''}`} role="radiogroup" aria-label={label}>
      {all.map((o) => (
        <label key={o.value}>
          <input type="radio" name={name} value={o.value} checked={value === o.value} onChange={() => onChange(o.value)} />
          {value === o.value && (
            <motion.span layoutId={`seg-${name}`} className="px-seg-pill" data-none={o.value === '' || undefined} transition={{ type: 'spring', duration: 0.3, bounce: 0.1 }} />
          )}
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
