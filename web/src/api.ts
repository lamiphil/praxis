export type WeekDay = {
  date: string; letter: string; number: string; label: string;
  saved: boolean; selected: boolean; today: boolean; future: boolean;
};
export type Period = 'day' | 'week' | 'month';
export type Habit = {
  id: number; name: string; criterion: string; done: boolean;
  categoryId: number | null; suivi: boolean; period: Period; target: number; periodDone: number; hidden: boolean;
};
export type Category = {
  id: number; name: string; emoji: string; color: string; position: number;
  habitCount: number; measurementCount: number;
};
export type ScaleOption = { value: string; label: string };
export type ScaleDirection = 'neutral' | 'higher' | 'lower';
export type Measurement = {
  id: number; name: string; unit: string; hint: string; isScale: boolean; scale: ScaleOption[]; scaleDirection: ScaleDirection;
  step: string; min: string; max: string; targetMin: string; targetMax: string; targetLabel: string;
  default: string; value: string; categoryId: number | null; hidden: boolean;
};
export type Day = {
  date: string; today: string; previous: string; next: string; canGoNext: boolean;
  eyebrow: string; label: string; saved: boolean;
  habits: Habit[]; measurements: Measurement[]; week: WeekDay[]; categories: Category[];
};

// Every call goes through here: 401 means the session expired, so go log in.
export async function request(path: string, init?: RequestInit): Promise<Response> {
  const response = await fetch(path, { credentials: 'same-origin', ...init });
  if (response.status === 401) {
    location.href = '/login';
    throw new Error(document.documentElement.lang === 'en' ? 'Session expired' : 'Session expirée');
  }
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error ?? `${document.documentElement.lang === 'en' ? 'Error' : 'Erreur'} ${response.status}`);
  }
  return response;
}

export async function fetchDay(date: string): Promise<Day> {
  const query = date ? `?date=${encodeURIComponent(date)}` : '';
  return (await request(`/api/day${query}`)).json();
}

export type Draft = {
  date: string;
  done: Set<number>;
  values: Map<number, string>;
};

export function draftFrom(day: Day): Draft {
  return {
    date: day.date,
    done: new Set(day.habits.filter((h) => h.done).map((h) => h.id)),
    values: new Map(day.measurements.map((m) => [m.id, m.value])),
  };
}

// Same form fields as the HTML Journée, so the server reuses one parser.
function body(draft: Draft): URLSearchParams {
  const params = new URLSearchParams();
  params.set('date', draft.date);
  draft.done.forEach((id) => params.append('habit', String(id)));
  draft.values.forEach((value, id) => {
    params.append('measurement', String(id));
    params.set(`m_${id}`, value);
  });
  return params;
}

export async function saveDraft(draft: Draft, keepalive = false): Promise<void> {
  await request('/api/day', { method: 'POST', body: body(draft), keepalive });
}

export async function getJSON<T>(path: string): Promise<T> {
  return (await request(path)).json();
}

export async function postForm(path: string, params: URLSearchParams): Promise<void> {
  await request(path, { method: 'POST', body: params });
}
