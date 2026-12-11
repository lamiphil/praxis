import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { getJSON } from './api';

// Loads one JSON resource and keeps the last good data while a new path loads,
// so pages do not flash empty between months or ranges.
export function useResource<T>(path: string) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState('');
  const request = useRef(0);
  const reload = useCallback(async () => {
    const id = ++request.current;
    try {
      const next = await getJSON<T>(path);
      if (id !== request.current) return;
      setData(next);
      setError('');
    } catch (e) {
      if (id === request.current) setError(e instanceof Error ? e.message : String(e));
    }
  }, [path]);
  useEffect(() => { reload(); }, [reload]);
  return { data, error, reload };
}

export function useTitle(title: string) {
  useEffect(() => { document.title = `${title} · Praxis`; }, [title]);
}

export function useQuery(href: string) {
  return new URLSearchParams(href.split('?')[1] ?? '');
}

// True with a mouse or trackpad. Used to turn off swipe-to-navigate, which
// fights text selection on a computer.
export function useFinePointer() {
  return useSyncExternalStore(
    (notify) => {
      const query = matchMedia('(pointer: fine)');
      query.addEventListener('change', notify);
      return () => query.removeEventListener('change', notify);
    },
    () => matchMedia('(pointer: fine)').matches,
  );
}

// ← and → move to the previous or next period, unless focus is in a field
// that uses the arrow keys itself.
export function useArrowKeys(onLeft: () => void, onRight: () => void, enabled = true) {
  const handlers = useRef({ onLeft, onRight });
  handlers.current = { onLeft, onRight };
  useEffect(() => {
    if (!enabled) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
      const target = event.target as HTMLElement | null;
      if (target?.closest('textarea, select, [contenteditable], [role="radiogroup"], [role="dialog"], input:not([type="checkbox"])')) return;
      event.preventDefault();
      if (event.key === 'ArrowLeft') handlers.current.onLeft(); else handlers.current.onRight();
    };
    addEventListener('keydown', onKey);
    return () => removeEventListener('keydown', onKey);
  }, [enabled]);
}
