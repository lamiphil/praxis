import { useCallback, useEffect, useRef, useState } from 'react';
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
