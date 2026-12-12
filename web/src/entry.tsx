import { useRef, useState } from 'react';
import type { Measurement } from './api';
import { display, parseEntry } from './measure';
import { RollingValue } from './ui';
import { text, useLanguage } from './i18n';

// The number between − and +: click or tap it to type a value. Enter or
// leaving the field keeps it, Escape cancels.
export function ValueEntry({ m, value, onChange, big }: {
  m: Measurement; value: string; onChange: (v: string) => void; big?: boolean;
}) {
  const { language } = useLanguage();
  const [draft, setDraft] = useState<string | null>(null);
  const cancelled = useRef(false);
  const label = `${m.name}${m.unit ? ` ${text(language, 'en', 'in')} ${m.unit}` : ''}`;

  if (draft !== null) {
    const input = (
      <input
        autoFocus
        type="text"
        inputMode="decimal"
        enterKeyHint="done"
        className={`px-entry-input${big ? ' px-sheet-number' : ''}`}
        aria-label={label}
        placeholder={m.default ? display(m.default) : '–'}
        value={draft}
        onFocus={(e) => e.currentTarget.select()}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') e.currentTarget.blur();
          if (e.key === 'Escape') { e.stopPropagation(); cancelled.current = true; e.currentTarget.blur(); }
        }}
        onBlur={() => {
          const next = cancelled.current ? null : parseEntry(m, draft);
          cancelled.current = false;
          if (next !== null && next !== value) onChange(next);
          setDraft(null);
        }}
      />
    );
    return big ? input : <span className="px-value">{input}</span>;
  }

  const open = () => setDraft(value === '' ? '' : display(value));
  const name = `${label}: ${value === '' ? text(language, 'vide', 'empty') : display(value)}, ${text(language, 'modifier', 'edit')}`;
  return big ? (
    <button type="button" className="px-entry px-sheet-number" aria-label={name} onClick={open}>{display(value)}</button>
  ) : (
    <button type="button" className="px-entry" aria-label={name} onClick={open}>
      <RollingValue value={value} placeholder={m.default} label={label} />
    </button>
  );
}
