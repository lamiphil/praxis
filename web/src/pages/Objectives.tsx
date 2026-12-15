import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { Chevron, Link, PageState } from '../chrome';
import { useQuery, useResource, useTitle } from '../hooks';
import { useLocation } from '../router';
import { CategoryPicker, useCategories } from '../categories';
import { postForm, type Category } from '../api';
import { DangerDelete, More, Sheet, SheetForm } from '../sheet';
import { text, useLanguage, type Language } from '../i18n';

type Status = 'achieved' | 'ahead' | 'on_track' | 'at_risk' | 'pending' | 'missed' | 'archived';
type Cadence = 'day' | 'week' | 'month' | 'year' | 'deadline';
type Evaluator = 'count' | 'threshold' | 'trend' | 'milestone';
type Importance = 'low' | 'normal' | 'high';
type Period = {
  start: string; end: string; name: string; importance: Importance;
  target: number | null; actual: number | null; score: number; met: boolean; frozen: boolean;
};
export type Objective = {
  id: number; name: string; evaluator: Evaluator; habitId: number | null; measurementId: number | null;
  cadence: Cadence; target: number | null; comparator: '>=' | '<='; baseline: number | null;
  startDate: string; deadline: string; importance: Importance; categoryId: number | null;
  achievedOn: string; archived: boolean; position: number;
  sourceName: string; sourceUnit: string; current: Period | null; progress: number; expected: number;
  status: Status; hits: number; judged: number; discipline: number; streak: number; history: Period[] | null;
};
type RecapItem = {
  objectiveId: number; name: string; importance: Importance; categoryId: number | null; cadence: Cadence;
  score: number; hits: number; judged: number; met: boolean; delta: number | null; streak: number;
};
type RecapCadence = Exclude<Cadence, 'deadline'>;
type Recap = {
  cadence: RecapCadence; start: string; end: string; final: boolean;
  score: number; met: number; total: number; items: RecapItem[]; wins: RecapItem[]; improved: RecapItem[]; watch: RecapItem[];
  signature: { kind: 'streak' | 'best'; name: string; value: number; cadence: Cadence } | null;
  reflection: { worked: string; blocked: string; note: string; choices: Record<string, string> | null; saved: boolean };
};
type Source = { id: number; name: string; unit: string; kind: string; suggested: number | null; suggestedFrom: string; suggestedTo: string; suggestedCount: number };
type Data = {
  today: string; window: number; progress: number; discipline: number;
  categories: { categoryId: number; progress: number; discipline: number }[];
  objectives: Objective[]; recaps: Recap[]; habits: Source[]; measurements: Source[]; new: Objective;
};

// ---------- formatting ----------

const locale = (language: Language) => (language === 'fr' ? 'fr-CA' : 'en-CA');
const num = (value: number | null, language: Language) =>
  value == null ? '—' : new Intl.NumberFormat(locale(language), { maximumFractionDigits: 2 }).format(value);
const asDate = (iso: string) => new Date(`${iso}T12:00:00Z`);
function date(iso: string, language: Language, withYear = false) {
  if (!iso) return '';
  return new Intl.DateTimeFormat(locale(language), { day: 'numeric', month: 'short', ...(withYear ? { year: 'numeric' } : {}), timeZone: 'UTC' }).format(asDate(iso));
}
const longDate = (iso: string, language: Language) =>
  new Intl.DateTimeFormat(locale(language), { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC' }).format(asDate(iso));
const range = (start: string, end: string, language: Language) =>
  start === end ? date(start, language) : `${date(start, language)} – ${date(end, language)}`;
const step5 = (v: number) => (v < 0 ? undefined : Math.min(100, Math.max(0, Math.round(v / 5) * 5)));
const withUnit = (value: string, unit: string) => (unit ? `${value} ${unit}` : value);

function statusLabel(status: Status, language: Language) {
  const labels: Record<Status, [string, string]> = {
    achieved: ['Atteint', 'Achieved'], ahead: ['En avance', 'Ahead'], on_track: ['Dans les temps', 'On track'],
    at_risk: ['À risque', 'At risk'], pending: ['À venir', 'Pending'], missed: ['Manqué', 'Missed'], archived: ['Archivé', 'Archived'],
  };
  return text(language, ...labels[status]);
}

function horizonLabel(cadence: Cadence, language: Language) {
  const labels: Record<Cadence, [string, string]> = {
    day: ['Chaque jour', 'Every day'], week: ['Chaque semaine', 'Every week'], month: ['Chaque mois', 'Every month'],
    year: ['Chaque année', 'Every year'], deadline: ['Échéances', 'Deadlines'],
  };
  return text(language, ...labels[cadence]);
}

function unitWord(cadence: Cadence, n: number, language: Language) {
  const words: Record<Cadence, [string, string, string, string]> = {
    day: ['jour', 'jours', 'day', 'days'], week: ['sem.', 'sem.', 'week', 'weeks'], month: ['mois', 'mois', 'month', 'months'],
    year: ['an', 'ans', 'year', 'years'], deadline: ['fois', 'fois', 'time', 'times'],
  };
  const [fo, fm, eo, em] = words[cadence];
  return text(language, n > 1 ? fm : fo, n > 1 ? em : eo);
}

function nowWord(cadence: Cadence, language: Language) {
  const words: Record<Cadence, [string, string]> = {
    day: ['aujourd’hui', 'today'], week: ['cette sem.', 'this week'], month: ['ce mois', 'this month'], year: ['cette année', 'this year'], deadline: ['', ''],
  };
  return text(language, ...words[cadence]);
}

// Where the objective stands right now, in one short line.
function summary(o: Objective, language: Language) {
  const c = o.current;
  switch (o.evaluator) {
    case 'milestone':
      if (o.achievedOn) return `${text(language, 'Atteint le', 'Reached on')} ${date(o.achievedOn, language)}`;
      return o.deadline ? `${text(language, 'Avant le', 'By')} ${date(o.deadline, language, true)}` : text(language, 'Sans échéance', 'No deadline');
    case 'count':
      if (o.cadence === 'day') return c?.met ? text(language, 'Fait aujourd’hui', 'Done today') : text(language, 'À faire aujourd’hui', 'To do today');
      return `${num(c?.actual ?? 0, language)}/${num(o.target, language)} ${o.cadence === 'deadline' ? '' : nowWord(o.cadence, language)}`.trim();
    case 'threshold': {
      if (c?.actual == null) return text(language, 'Aucune valeur', 'No value yet');
      return `${text(language, 'moy.', 'avg')} ${withUnit(num(c.actual, language), o.sourceUnit)}`;
    }
    case 'trend':
      return `${c?.actual == null ? num(o.baseline, language) : num(c.actual, language)} → ${withUnit(num(o.target, language), o.sourceUnit)}`;
  }
}

// The right-hand side of the card footer: the rule or the deadline.
function aside(o: Objective, language: Language) {
  if (o.evaluator === 'milestone') return '';
  if (o.streak >= 2) return `${text(language, 'série', 'streak')} ${o.streak} ${unitWord(o.cadence, o.streak, language)}`;
  if (o.evaluator === 'threshold') return `${o.comparator === '<=' ? '≤' : '≥'} ${withUnit(num(o.target, language), o.sourceUnit)}`;
  if (o.cadence === 'deadline' && o.deadline) return date(o.deadline, language, true);
  return '';
}

const behind = (o: Objective) => o.expected >= 0 && o.progress >= 0 && o.progress < o.expected - 15;

// ---------- small components ----------

function Icon({ d }: { d: string }) {
  return <svg viewBox="0 0 24 24" aria-hidden="true"><path d={d} /></svg>;
}
const PLUS = 'M12 5v14M5 12h14';
const MINUS = 'M5 12h14';
const SPARK = 'm12 3 1.4 4.6L18 9l-4.6 1.4L12 15l-1.4-4.6L6 9l4.6-1.4L12 3Zm7 12 .7 2.3L22 18l-2.3.7L19 21l-.7-2.3L16 18l2.3-.7L19 15Z';
const CLOSE = 'm7 7 10 10M17 7 7 17';
const BACK = 'm15 18-6-6 6-6';
const CHEV = 'm9 18 6-6-6-6';
const TARGET = 'M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17Zm0 4a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9Z';

function Pill({ status, language }: { status: Status; language: Language }) {
  return <span className="ds-pill" data-status={status}>{statusLabel(status, language)}</span>;
}

function Track({ value, expected, large, tone }: { value: number; expected?: number; large?: boolean; tone?: 'warm' }) {
  const e = expected !== undefined && expected > 0 && expected < 100 ? step5(expected) : undefined;
  return (
    <span className={`ds-track${large ? ' is-lg' : ''}`} data-p={step5(value)} data-tone={tone} aria-hidden="true">
      <b />{e !== undefined && e > 0 && e < 100 && <i data-e={e} />}
    </span>
  );
}

function Seg<T extends string>({ name, label, value, options, onChange, disabled, dense }: {
  name?: string; label: string; value: T; options: [T, string][]; onChange: (v: T) => void; disabled?: boolean; dense?: boolean;
}) {
  const onKey = (event: KeyboardEvent<HTMLDivElement>) => {
    if (disabled || (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft')) return;
    event.preventDefault();
    const i = options.findIndex(([v]) => v === value);
    const next = options[(i + (event.key === 'ArrowRight' ? 1 : options.length - 1)) % options.length][0];
    onChange(next);
    (event.currentTarget.querySelector(`[data-v="${next}"]`) as HTMLButtonElement | null)?.focus();
  };
  return (
    <div className={`ds-seg${dense ? ' is-dense' : ''}`} role="radiogroup" aria-label={label} onKeyDown={onKey}>
      {name && <input type="hidden" name={name} value={value} />}
      {options.map(([v, l]) => (
        <button key={v} type="button" role="radio" data-v={v} aria-checked={value === v} tabIndex={value === v ? 0 : -1}
          disabled={disabled && value !== v} onClick={() => onChange(v)}>{l}</button>
      ))}
    </div>
  );
}

function catOf(categories: Category[], id: number | null) {
  return categories.find((c) => c.id === id) ?? null;
}

function Glyph({ c, name }: { c: Category | null; name: string }) {
  return <>{c?.emoji || (c?.name ?? name).trim().charAt(0).toUpperCase()}</>;
}

// ---------- page ----------

type Open = { kind: 'detail'; o: Objective } | { kind: 'edit'; o: Objective; isNew: boolean };

function recapTitle(r: Recap, language: Language) {
  const titles: Record<RecapCadence, [string, string]> = {
    day: ['Récap d’hier', 'Yesterday'], week: ['Récap de la semaine', 'Weekly recap'],
    month: ['Récap du mois', 'Monthly recap'], year: ['Récap de l’année', 'Yearly recap'],
  };
  return text(language, ...titles[r.cadence]);
}

function readyTitle(r: Recap, language: Language) {
  const titles: Record<RecapCadence, [string, string]> = {
    day: ['Ta journée d’hier est prête', 'Yesterday is ready'], week: ['Ta semaine est prête', 'Your week is ready'],
    month: ['Ton mois est prêt', 'Your month is ready'], year: ['Ton année est prête', 'Your year is ready'],
  };
  return text(language, ...titles[r.cadence]);
}

export function ObjectivesPage() {
  const { language } = useLanguage();
  useTitle(text(language, 'Objectifs', 'Objectives'));
  const jours = useQuery(useLocation()).get('jours') ?? '';
  const { data, error, reload } = useResource<Data>(`/api/objectives${jours ? `?jours=${encodeURIComponent(jours)}` : ''}`);
  const categories = useCategories().data?.categories ?? [];
  const [open, setOpen] = useState<Open | null>(null);
  const [story, setStory] = useState<Recap | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;

  const saved = async () => { setOpen(null); await reload(); };
  const active = data.objectives.filter((o) => !o.archived);
  const archived = data.objectives.filter((o) => o.archived);
  const attention = active.filter((o) => o.status === 'at_risk' || o.status === 'missed');
  const order: RecapCadence[] = ['week', 'month', 'year', 'day'];
  const ready = order.map((c) => data.recaps.find((r) => r.cadence === c && !r.reflection.saved)).find(Boolean) ?? null;
  const activeCount = active.length;

  const card = (o: Objective) => (
    <button key={o.id} type="button" className="ds-card" data-color={catOf(categories, o.categoryId)?.color} onClick={() => setOpen({ kind: 'detail', o })}>
      <span className="ds-row">
        <span className="ds-dot" />
        <span className="ds-row-main"><span className="ds-row-title">{o.name}</span></span>
        {o.importance === 'high' && <span className="ds-weight" aria-label={text(language, 'Importance haute', 'High importance')}>×2</span>}
        <Pill status={o.status} language={language} />
      </span>
      {o.evaluator !== 'milestone' && (
        <span className="obj-track"><Track value={o.progress} expected={o.cadence === 'day' ? undefined : o.expected} tone={behind(o) ? 'warm' : undefined} /></span>
      )}
      <span className="ds-foot"><span className="ds-num">{summary(o, language)}</span><span className="ds-num">{aside(o, language)}</span></span>
    </button>
  );

  const alert = (o: Objective) => {
    const c = catOf(categories, o.categoryId);
    return (
      <button key={o.id} type="button" className="ds-card" onClick={() => setOpen({ kind: 'detail', o })}>
        <span className="ds-row">
          <span className="ds-tile" data-tone={o.status === 'missed' ? 'danger' : 'warm'}><Glyph c={c} name={o.name} /></span>
          <span className="ds-row-main"><span className="ds-row-title">{o.name}</span><span className="ds-meta ds-num">{summary(o, language)}</span></span>
          <Pill status={o.status} language={language} />
        </span>
      </button>
    );
  };

  return (
    <main id="main" className="set-page obj-page">
      <header className="ds-head">
        <div>
          <p className="ds-eyebrow">{longDate(data.today, language)}</p>
          <h1 className="ds-title">{text(language, 'Objectifs', 'Objectives')}</h1>
        </div>
        <button type="button" className="ds-icon-btn" aria-label={text(language, 'Nouvel objectif', 'New objective')} onClick={() => setOpen({ kind: 'edit', o: data.new, isNew: true })}>
          <Icon d={PLUS} />
        </button>
      </header>

      <section className="ds-score-grid" aria-label={text(language, 'Indicateurs', 'Indicators')}>
        <div className="ds-card is-glow ds-score-card">
          <span className="ds-score-top"><span>{text(language, 'Progression', 'Progress')}</span></span>
          <span className="ds-score">{data.progress < 0 ? '—' : data.progress}{data.progress >= 0 && <small>%</small>}</span>
          <span className="ds-meta">{text(language, `${activeCount} objectif${activeCount > 1 ? 's' : ''} actif${activeCount > 1 ? 's' : ''}`, `${activeCount} active objective${activeCount > 1 ? 's' : ''}`)}</span>
        </div>
        <div className="ds-card is-glow ds-score-card obj-glow-blue">
          <span className="ds-score-top"><span>{text(language, 'Discipline', 'Discipline')}</span></span>
          <span className="ds-score">{data.discipline < 0 ? '—' : data.discipline}{data.discipline >= 0 && <small>%</small>}</span>
          <nav className="ds-seg is-compact" aria-label={text(language, 'Fenêtre de la discipline', 'Discipline window')}>
            {[30, 90, 365].map((n) => (
              <Link key={n} href={`/objectives?jours=${n}`} aria-current={n === data.window ? 'page' : undefined}>{n === 365 ? text(language, '1 an', '1 yr') : `${n} ${text(language, 'j', 'd')}`}</Link>
            ))}
          </nav>
        </div>
      </section>

      {ready && (
        <button type="button" className="ds-card ds-banner obj-banner" onClick={() => setStory(ready)}>
          <span className="ds-tile"><Icon d={SPARK} /></span>
          <span><strong>{readyTitle(ready, language)}</strong><span className="ds-meta">{range(ready.start, ready.end, language)} · {text(language, 'revue guidée', 'guided review')}</span></span>
          <svg className="ds-chev" viewBox="0 0 24 24" aria-hidden="true"><path d={CHEV} /></svg>
        </button>
      )}

      {active.length === 0 && (
        <div className="ds-empty obj-empty">
          <span className="ds-tile" data-tone="blue"><Icon d={TARGET} /></span>
          <p>{text(language, 'Aucun objectif pour l’instant. Crée-en un à partir d’une habitude, d’une mesure ou d’un jalon.', 'No objectives yet. Create one from a habit, a measurement or a milestone.')}</p>
          <button type="button" className="ds-btn ds-btn-primary" onClick={() => setOpen({ kind: 'edit', o: data.new, isNew: true })}>{text(language, 'Nouvel objectif', 'New objective')}</button>
        </div>
      )}

      {attention.length > 0 && (
        <section aria-labelledby="obj-attention">
          <div className="ds-section"><h2 id="obj-attention">{text(language, 'À surveiller', 'Needs attention')}</h2><span className="ds-count">{attention.length}</span></div>
          <div className="ds-stack">{attention.map(alert)}</div>
        </section>
      )}

      {(['day', 'week', 'month', 'year', 'deadline'] as Cadence[]).map((h) => {
        const items = active.filter((o) => o.cadence === h);
        if (items.length === 0) return null;
        return (
          <section key={h} aria-labelledby={`obj-${h}`}>
            <div className="ds-section"><h2 id={`obj-${h}`}>{horizonLabel(h, language)}</h2></div>
            <div className="ds-stack">{items.map(card)}</div>
          </section>
        );
      })}

      {data.recaps.length > 0 && (
        <section aria-labelledby="obj-recaps">
          <div className="ds-section"><h2 id="obj-recaps">{text(language, 'Récaps', 'Recaps')}</h2></div>
          <div className="ds-stack">
            {data.recaps.map((r) => (
              <button key={r.cadence} type="button" className="ds-card" onClick={() => setStory(r)}>
                <span className="ds-row">
                  <span className="ds-tile is-sm" data-tone={r.reflection.saved ? 'blue' : undefined}><Icon d={SPARK} /></span>
                  <span className="ds-row-main"><span className="ds-row-title">{recapTitle(r, language)}</span><span className="ds-meta">{range(r.start, r.end, language)}{!r.final && ` · ${text(language, 'provisoire', 'provisional')}`}</span></span>
                  <span className="obj-recap-score ds-num">{r.score < 0 ? '—' : `${r.score} %`}</span>
                </span>
              </button>
            ))}
          </div>
        </section>
      )}

      {data.categories.length > 0 && (
        <section aria-labelledby="obj-cats">
          <div className="ds-section"><h2 id="obj-cats">{text(language, 'Par catégorie', 'By category')}</h2><span className="ds-count">{text(language, 'Prog. · Disc.', 'Prog. · Disc.')}</span></div>
          <div className="ds-card obj-cats">
            {data.categories.map((s) => {
              const c = catOf(categories, s.categoryId);
              if (!c) return null;
              return (
                <div key={s.categoryId} className="ds-row" data-color={c.color}>
                  <span className="ds-tile is-sm obj-cat-tile"><Glyph c={c} name={c.name} /></span>
                  <span className="ds-row-main ds-row-title">{c.name}</span>
                  <span className="ds-meta ds-num">{s.progress < 0 ? '—' : s.progress} · {s.discipline < 0 ? '—' : s.discipline}</span>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {archived.length > 0 && (
        <details className="set-archived obj-archived">
          <summary>{text(language, 'Archivés', 'Archived')} · {archived.length}<Chevron /></summary>
          <div className="ds-stack">{archived.map(card)}</div>
        </details>
      )}

      <p className="ds-hint obj-explain">{text(language, 'Scores pondérés par importance (faible ×0,5 · normale ×1 · haute ×2). La discipline fait d’abord la moyenne de chaque objectif récurrent.', 'Scores weighted by importance (low ×0.5 · normal ×1 · high ×2). Discipline averages each recurring objective first.')}</p>

      <Sheet item={open} onClose={() => setOpen(null)} form
        title={(o) => (o.kind === 'edit' && o.isNew ? text(language, 'Nouvel objectif', 'New objective') : o.o.name)}>
        {(o) => o.kind === 'detail'
          ? <Detail key={`d${o.o.id}`} o={o.o} onEdit={() => setOpen({ kind: 'edit', o: o.o, isNew: false })} onSaved={saved} />
          : <ObjectiveForm key={o.isNew ? 'new' : `e${o.o.id}`} o={o.o} isNew={o.isNew} data={data} onSaved={saved} />}
      </Sheet>
      {story && <Story recap={story} attention={attention} categories={categories} onClose={() => setStory(null)} onSaved={reload} />}
    </main>
  );
}

// ---------- detail ----------

function periodValue(o: Objective, p: Period, language: Language) {
  if (o.evaluator === 'count') return `${num(p.actual, language)}/${num(p.target, language)}`;
  if (o.evaluator === 'milestone') return p.met ? '✓' : '—';
  return withUnit(num(p.actual, language), o.sourceUnit);
}

function Detail({ o, onEdit, onSaved }: { o: Objective; onEdit: () => void; onSaved: () => unknown }) {
  const { language } = useLanguage();
  const history = o.history ?? [];
  const showPace = o.cadence !== 'day' && o.evaluator !== 'milestone' && o.expected >= 0 && o.expected < 100;
  const importance: Record<Importance, [string, string]> = { low: ['Faible ×0,5', 'Low ×0.5'], normal: ['Normale ×1', 'Normal ×1'], high: ['Haute ×2', 'High ×2'] };
  const cadence: Record<Cadence, [string, string]> = { day: ['Quotidien', 'Daily'], week: ['Hebdo', 'Weekly'], month: ['Mensuel', 'Monthly'], year: ['Annuel', 'Yearly'], deadline: ['Échéance', 'Deadline'] };
  return (
    <SheetForm action="/api/objectives/archive" onSaved={onSaved} label={o.name}>
      <input type="hidden" name="id" value={o.id} />
      <div className="ds-form">
        <div className="obj-chips">
          <Pill status={o.status} language={language} />
          <span className="ds-pill">{text(language, ...cadence[o.cadence])}</span>
          {o.sourceName && <span className="ds-pill">{o.sourceName}</span>}
        </div>
        <div className="ds-card">
          <div className="obj-hero">
            <span className="ds-score">{o.progress < 0 ? '—' : o.progress}{o.progress >= 0 && <small>%</small>}</span>
            <span className="ds-meta ds-num">{summary(o, language)}</span>
          </div>
          {o.evaluator !== 'milestone' && <span className="obj-hero-track"><Track large value={o.progress} expected={showPace ? o.expected : undefined} tone={behind(o) ? 'warm' : undefined} /></span>}
          {showPace && (
            <div className="ds-foot"><span>{text(language, 'Réel', 'Actual')} {o.progress < 0 ? '—' : `${o.progress} %`}</span><span>{text(language, 'Attendu', 'Expected')} {o.expected} %</span></div>
          )}
        </div>
        {showPace && o.progress >= 0 && (
          <p className="ds-note" data-tone={behind(o) ? 'warm' : undefined}>
            {behind(o)
              ? text(language, `Tu es ${o.expected - o.progress} points sous le rythme attendu. Un petit effort cette période te remet dans les temps.`, `You are ${o.expected - o.progress} points behind the expected pace. A small push this period gets you back on track.`)
              : text(language, 'Au rythme actuel, tu atteins la cible à temps.', 'At this pace, you will reach the target on time.')}
          </p>
        )}
        <div className="ds-stats">
          {o.cadence !== 'deadline' && <>
            <div className="ds-stat"><b>{o.discipline < 0 ? '—' : o.discipline}{o.discipline >= 0 && <small>%</small>}</b><span>{text(language, 'Discipline', 'Discipline')} · {o.hits}/{o.judged}</span></div>
            <div className="ds-stat"><b>{o.streak}</b><span>{text(language, 'Série', 'Streak')} · {unitWord(o.cadence, o.streak, language)}</span></div>
          </>}
          <div className="ds-stat"><b className="obj-stat-text">{text(language, ...importance[o.importance])}</b><span>{text(language, 'Importance', 'Importance')}</span></div>
        </div>
        {history.length > 0 && (
          <div className="ds-card">
            <div className="ds-section obj-hist-head"><h2>{text(language, 'Périodes closes', 'Closed periods')}</h2></div>
            <div className="ds-history">
              {history.map((p) => (
                <div key={p.start}>
                  <span>{range(p.start, p.end, language)}</span>
                  <span className="ds-num">{periodValue(o, p, language)}</span>
                  <strong data-met={p.met || undefined}>{p.score} %</strong>
                </div>
              ))}
            </div>
            <p className="ds-hint obj-frozen">{text(language, 'Figées : modifier l’objectif ne change que la suite.', 'Frozen: editing only changes what comes next.')}</p>
          </div>
        )}
      </div>
      <DangerDelete action="/api/objectives/delete" name={o.name} valueCount={0}>
        {o.archived
          ? <button type="submit" className="ds-btn ds-btn-secondary" data-field="archived" data-value="">{text(language, 'Réactiver', 'Reactivate')}</button>
          : <button type="submit" className="ds-btn ds-btn-secondary" data-field="archived" data-value="1">{text(language, 'Archiver', 'Archive')}</button>}
        {o.evaluator === 'milestone' && !o.archived
          ? <button type="submit" className="ds-btn ds-btn-primary" data-action="/api/objectives/milestone" data-field="achieved" data-value={o.achievedOn ? '' : '1'}>
              {o.achievedOn ? text(language, 'Annuler l’atteinte', 'Undo reached') : text(language, 'Marquer atteint', 'Mark reached')}
            </button>
          : <button type="button" className="ds-btn ds-btn-primary" onClick={onEdit}>{text(language, 'Modifier', 'Edit')}</button>}
      </DangerDelete>
      {o.evaluator === 'milestone' && !o.archived && <button type="button" className="ds-btn ds-btn-ghost obj-edit-link" onClick={onEdit}>{text(language, 'Modifier', 'Edit')}</button>}
    </SheetForm>
  );
}

// ---------- form ----------

const MAX_COUNT: Record<Cadence, number> = { day: 1, week: 7, month: 31, year: 366, deadline: 9999 };

function ObjectiveForm({ o, isNew, data, onSaved }: { o: Objective; isNew: boolean; data: Data; onSaved: () => unknown }) {
  const { language } = useLanguage();
  const [name, setName] = useState(o.name);
  const [evaluator, setEvaluator] = useState<Evaluator>(o.evaluator);
  const [cadence, setCadence] = useState<Cadence>(o.cadence);
  const [comparator, setComparator] = useState(o.comparator);
  const [importance, setImportance] = useState<Importance>(o.importance);
  const [habitId, setHabitId] = useState(o.habitId == null ? '' : String(o.habitId));
  const [measurementId, setMeasurementId] = useState(o.measurementId == null ? '' : String(o.measurementId));
  const [target, setTarget] = useState(o.target == null ? '' : String(o.target));
  const [count, setCount] = useState(o.target && o.evaluator === 'count' ? o.target : 3);
  const [baseline, setBaseline] = useState(o.baseline == null ? '' : String(o.baseline));
  const [deadline, setDeadline] = useState(o.deadline);
  const locked = !isNew;
  const fixedDeadline = evaluator === 'trend' || evaluator === 'milestone';
  const cad: Cadence = fixedDeadline ? 'deadline' : cadence;
  const measurement = data.measurements.find((m) => String(m.id) === measurementId);
  const habit = data.habits.find((h) => String(h.id) === habitId);
  const maxCount = MAX_COUNT[cad];
  const shownCount = Math.min(count, maxCount);

  const pickMeasurement = (id: string) => {
    setMeasurementId(id);
    const m = data.measurements.find((x) => String(x.id) === id);
    if (evaluator === 'trend' && baseline === '' && m?.suggested != null) setBaseline(String(m.suggested));
  };

  const per: Record<Cadence, [string, string]> = {
    day: ['chaque jour', 'every day'], week: ['chaque semaine', 'every week'], month: ['chaque mois', 'every month'],
    year: ['chaque année', 'every year'], deadline: [deadline ? `d’ici le ${date(deadline, 'fr', true)}` : 'd’ici l’échéance', deadline ? `by ${date(deadline, 'en', true)}` : 'by the deadline'],
  };
  const unit = measurement?.unit ? ` ${measurement.unit}` : '';
  const preview = (() => {
    switch (evaluator) {
      case 'count':
        if (!habit) return '';
        return cad === 'day'
          ? text(language, `${habit.name} ${per.day[0]}`, `${habit.name} ${per.day[1]}`)
          : text(language, `${habit.name} au moins ${shownCount} fois ${per[cad][0]}`, `${habit.name} at least ${shownCount} times ${per[cad][1]}`);
      case 'threshold':
        if (!measurement || !target) return '';
        return text(language, `${measurement.name} : moyenne ${comparator === '<=' ? '≤' : '≥'} ${target}${unit} ${per[cad][0]}`, `${measurement.name}: average ${comparator === '<=' ? '≤' : '≥'} ${target}${unit} ${per[cad][1]}`);
      case 'trend':
        if (!measurement || !target) return '';
        return text(language, `${measurement.name} de ${baseline || '?'} à ${target}${unit} ${per.deadline[0]}`, `${measurement.name} from ${baseline || '?'} to ${target}${unit} ${per.deadline[1]}`);
      case 'milestone':
        return name ? `${name}${deadline ? text(language, `, avant le ${date(deadline, 'fr', true)}`, `, by ${date(deadline, 'en', true)}`) : ''}` : '';
    }
  })();

  return (
    <SheetForm action="/api/objectives" onSaved={onSaved} label={isNew ? text(language, 'Nouvel objectif', 'New objective') : o.name}>
      {!isNew && <input type="hidden" name="id" value={o.id} />}
      <input type="hidden" name="cadence" value={cad} />
      <div className="ds-form">
        <label className="ds-field">
          <span>{text(language, 'Nom', 'Name')}</span>
          <input name="name" value={name} onChange={(e) => setName(e.target.value)} required maxLength={80} placeholder={text(language, 'ex. Lire 3 fois par semaine', 'e.g. Read 3 times a week')} />
        </label>
        <div className="ds-field">
          <span>{text(language, 'Mesuré par', 'Measured by')}</span>
          <Seg name="evaluator" label={text(language, 'Mesuré par', 'Measured by')} value={evaluator} onChange={setEvaluator} disabled={locked} options={[
            ['count', text(language, 'Habitude', 'Habit')], ['threshold', text(language, 'Seuil', 'Threshold')],
            ['trend', text(language, 'Tendance', 'Trend')], ['milestone', text(language, 'Jalon', 'Milestone')],
          ]} />
          <p className="ds-hint">{{
            count: text(language, 'Compte les jours où l’habitude est cochée.', 'Counts the days the habit is ticked.'),
            threshold: text(language, 'Compare la moyenne d’une mesure à un seuil.', 'Compares a measurement’s average to a threshold.'),
            trend: text(language, 'Fait passer une mesure d’un point de départ à une cible.', 'Moves a measurement from a starting point to a target.'),
            milestone: text(language, 'Un accomplissement unique, coché à la main.', 'A one-off achievement you tick yourself.'),
          }[evaluator]}</p>
        </div>

        {evaluator === 'count' && (
          <label className="ds-field">
            <span>{text(language, 'Habitude', 'Habit')}</span>
            <select name="habit_id" value={habitId} onChange={(e) => setHabitId(e.target.value)} required>
              <option value="" disabled>{text(language, 'Choisir…', 'Choose…')}</option>
              {data.habits.map((h) => <option key={h.id} value={h.id}>{h.name}</option>)}
            </select>
          </label>
        )}
        {(evaluator === 'threshold' || evaluator === 'trend') && (
          <label className="ds-field">
            <span>{text(language, 'Mesure', 'Measurement')}</span>
            <select name="measurement_id" value={measurementId} onChange={(e) => pickMeasurement(e.target.value)} required>
              <option value="" disabled>{text(language, 'Choisir…', 'Choose…')}</option>
              {data.measurements.map((m) => <option key={m.id} value={m.id}>{m.unit ? `${m.name} (${m.unit})` : m.name}</option>)}
            </select>
          </label>
        )}

        {!fixedDeadline && (
          <div className="ds-field">
            <span>{text(language, 'Rythme', 'Rhythm')}</span>
            <Seg dense label={text(language, 'Rythme', 'Rhythm')} value={cadence} onChange={setCadence} disabled={locked} options={[
              ['day', text(language, 'Jour', 'Day')], ['week', text(language, 'Semaine', 'Week')], ['month', text(language, 'Mois', 'Month')],
              ['year', text(language, 'Année', 'Year')], ['deadline', text(language, 'Échéance', 'Deadline')],
            ]} />
          </div>
        )}

        {evaluator === 'count' && cad !== 'day' && (
          <div className="ds-field">
            <span>{text(language, 'Nombre de fois', 'Number of times')}</span>
            <input type="hidden" name="target" value={shownCount} />
            <div className="obj-stepper">
              <button type="button" className="ds-icon-btn" aria-label={text(language, 'Moins', 'Less')} disabled={shownCount <= 1} onClick={() => setCount(Math.max(1, shownCount - 1))}><Icon d={MINUS} /></button>
              <output className="ds-num" aria-live="polite">{shownCount}</output>
              <button type="button" className="ds-icon-btn" aria-label={text(language, 'Plus', 'More')} disabled={shownCount >= maxCount} onClick={() => setCount(Math.min(maxCount, shownCount + 1))}><Icon d={PLUS} /></button>
              <span className="ds-meta">{per[cad][language === 'fr' ? 0 : 1]}</span>
            </div>
          </div>
        )}
        {evaluator === 'threshold' && (
          <div className="ds-form-grid">
            <div className="ds-field">
              <span>{text(language, 'Moyenne', 'Average')}</span>
              <Seg name="comparator" label={text(language, 'Moyenne', 'Average')} value={comparator} onChange={setComparator} options={[['>=', '≥'], ['<=', '≤']]} />
            </div>
            <label className="ds-field">
              <span>{text(language, 'Seuil', 'Threshold')}{unit && ` (${unit.trim()})`}</span>
              <input name="target" value={target} onChange={(e) => setTarget(e.target.value)} inputMode="decimal" required placeholder="7" />
            </label>
          </div>
        )}
        {evaluator === 'trend' && (<>
          <div className="ds-form-grid">
            <label className="ds-field">
              <span>{text(language, 'Départ', 'Start')}</span>
              <input name="baseline" value={baseline} onChange={(e) => setBaseline(e.target.value)} inputMode="decimal" required />
            </label>
            <label className="ds-field">
              <span>{text(language, 'Cible', 'Target')}</span>
              <input name="target" value={target} onChange={(e) => setTarget(e.target.value)} inputMode="decimal" required />
            </label>
          </div>
          {measurement && (
            <p className="ds-hint">
              {measurement.suggested == null
                ? text(language, 'Pas encore de valeurs pour suggérer un point de départ.', 'No values yet to suggest a starting point.')
                : <>
                    {text(language, `Suggéré : ${num(measurement.suggested, language)}, moyenne des ${measurement.suggestedCount} dernières valeurs (${range(measurement.suggestedFrom, measurement.suggestedTo, language)}).`,
                      `Suggested: ${num(measurement.suggested, language)}, mean of the last ${measurement.suggestedCount} values (${range(measurement.suggestedFrom, measurement.suggestedTo, language)}).`)}
                    {' '}<button type="button" className="ds-btn ds-btn-ghost" onClick={() => setBaseline(String(measurement.suggested))}>{text(language, 'Utiliser', 'Use')}</button>
                  </>}
            </p>
          )}
        </>)}

        <div className="ds-form-grid">
          <label className="ds-field">
            <span>{text(language, 'Début', 'Start')}</span>
            <input type="date" name="start_date" defaultValue={o.startDate} required />
          </label>
          {cad === 'deadline' && (
            <label className="ds-field">
              <span>{evaluator === 'milestone' ? text(language, 'Échéance (option)', 'Deadline (opt.)') : text(language, 'Échéance', 'Deadline')}</span>
              <input type="date" name="deadline" value={deadline} onChange={(e) => setDeadline(e.target.value)} required={evaluator !== 'milestone'} />
            </label>
          )}
        </div>

        <div className="ds-field">
          <span>{text(language, 'Importance', 'Importance')}</span>
          <Seg name="importance" label={text(language, 'Importance', 'Importance')} value={importance} onChange={setImportance} options={[
            ['low', text(language, 'Faible ×0,5', 'Low ×0.5')], ['normal', text(language, 'Normale ×1', 'Normal ×1')], ['high', text(language, 'Haute ×2', 'High ×2')],
          ]} />
        </div>

        {preview && (
          <div className="ds-preview" aria-live="polite">
            <span className="ds-meta">{text(language, 'Aperçu', 'Preview')}</span>
            <strong>{preview}</strong>
          </div>
        )}
      </div>
      <More open={o.categoryId != null || undefined}>
        <CategoryPicker initial={o.categoryId} />
      </More>
      {locked && <p className="ds-hint obj-frozen">{text(language, 'Le type et le rythme restent fixes une fois créés. Les autres changements valent pour les périodes à venir.', 'Type and rhythm stay fixed once created. Other changes apply to upcoming periods.')}</p>}
      <div className="sf-actions"><button type="submit" className="ds-btn ds-btn-primary is-wide obj-submit">{isNew ? text(language, 'Créer', 'Create') : text(language, 'Enregistrer', 'Save')}</button></div>
    </SheetForm>
  );
}

// ---------- recap story ----------

type Slide = { key: string; form?: boolean; body: ReactNode };

function RingScore({ score, label }: { score: number; label: string }) {
  const r = 86, c = 2 * Math.PI * r, p = Math.max(0, Math.min(100, score)) / 100;
  return (
    <div className="ds-ring">
      <svg viewBox="0 0 190 190" aria-hidden="true">
        <circle className="bg" cx="95" cy="95" r={r} />
        <circle className="fg" cx="95" cy="95" r={r} strokeDasharray={`${c * p} ${c}`} />
      </svg>
      <span className="ds-num">{score}<small>{label}</small></span>
    </div>
  );
}

function Story({ recap, attention, categories, onClose, onSaved }: {
  recap: Recap; attention: Objective[]; categories: Category[]; onClose: () => void; onSaved: () => unknown;
}) {
  const { language } = useLanguage();
  const [index, setIndex] = useState(0);
  const [choices, setChoices] = useState<Record<string, string>>(recap.reflection.choices ?? {});
  const [status, setStatus] = useState<{ kind: 'idle' | 'saved' | 'error'; msg: string }>({ kind: 'idle', msg: '' });
  const root = useRef<HTMLDivElement>(null);
  const closeBtn = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null;
    const overflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    closeBtn.current?.focus();
    return () => { document.body.style.overflow = overflow; previous?.focus?.(); };
  }, []);

  const glyph = (id: number | null, name: string) => <span className="ds-tile is-sm"><Glyph c={catOf(categories, id)} name={name} /></span>;
  const list = (items: RecapItem[], tail: (i: RecapItem) => ReactNode, watch = false) => (
    <ul className={`ds-s-list${watch ? ' is-watch' : ''}`}>
      {items.map((i) => <li key={i.objectiveId}>{glyph(i.categoryId, i.name)}<span>{i.name}</span><em>{tail(i)}</em></li>)}
    </ul>
  );
  const ratio = (i: RecapItem) => (i.judged > 1 ? `${i.hits}/${i.judged}` : `${i.score} %`);
  const full = recap.cadence !== 'day';
  const rich = recap.cadence === 'month' || recap.cadence === 'year';

  const nouns: Record<RecapCadence, { fr: string; fem: boolean; en: string; kfr: string; ken: string }> = {
    day: { fr: 'journée', fem: true, en: 'day', kfr: 'Hier', ken: 'Yesterday' },
    week: { fr: 'semaine', fem: true, en: 'week', kfr: 'Ta semaine', ken: 'Your week' },
    month: { fr: 'mois', fem: false, en: 'month', kfr: 'Ton mois', ken: 'Your month' },
    year: { fr: 'année', fem: true, en: 'year', kfr: 'Ton année', ken: 'Your year' },
  };
  const n = nouns[recap.cadence];
  const tier = recap.score >= 80 ? 0 : recap.score >= 50 ? 1 : 2;
  const adjFr = [['solide', 'solide'], ['correct', 'correcte'], ['à reprendre', 'à reprendre']][tier][n.fem ? 1 : 0];
  const adjEn = ['solid', 'decent', 'to rebuild'][tier];
  const deltas = recap.items.map((i) => i.delta).filter((d): d is number => d != null);
  const avgDelta = deltas.length ? Math.round(deltas.reduce((a, b) => a + b, 0) / deltas.length) : null;
  const signed = (v: number) => (v > 0 ? `+${v}` : `${v}`);

  const slides: Slide[] = [];
  slides.push({ key: 'intro', body: <>
    <p className="ds-s-kicker">{text(language, n.kfr, n.ken)}{!recap.final && ` · ${text(language, 'provisoire', 'provisional')}`}</p>
    <h2 className="ds-s-title">
      {language === 'fr' ? <>{n.fem ? 'Une' : 'Un'} {n.fr} <em>{adjFr}.</em></> : (tier === 2 ? <>A {n.en} <em>{adjEn}.</em></> : <>A <em>{adjEn}</em> {n.en}.</>)}
    </h2>
    <p className="ds-s-score">{recap.score < 0 ? '—' : recap.score}{recap.score >= 0 && <small>%</small>}</p>
    <div className="ds-s-stats">
      <div className="ds-s-stat"><b>{recap.met}/{recap.total}</b><span>{text(language, 'objectifs atteints', 'objectives met')}</span></div>
      {avgDelta != null
        ? <div className="ds-s-stat"><b>{signed(avgDelta)}</b><span>{text(language, 'points vs période passée', 'points vs last period')}</span></div>
        : <div className="ds-s-stat"><b>{recap.wins.length}</b><span>{text(language, 'victoires', 'wins')}</span></div>}
    </div>
  </> });

  if (!full) {
    slides.push({ key: 'glance', body: <>
      <p className="ds-s-kicker">{text(language, 'En bref', 'At a glance')}</p>
      <h2 className="ds-s-title">{recap.watch.length === 0 ? <>{text(language, 'Tout est ', 'All ')}<em>{text(language, 'coché.', 'done.')}</em></> : <>{text(language, 'Presque ', 'Almost ')}<em>{text(language, 'tout.', 'there.')}</em></>}</h2>
      {recap.wins.length > 0 && list(recap.wins, () => '✓')}
      {recap.watch.length > 0 && list(recap.watch, (i) => `${i.score} %`, true)}
    </> });
  } else {
    if (recap.wins.length > 0) slides.push({ key: 'wins', body: <>
      <p className="ds-s-kicker">{text(language, 'Victoires', 'Wins')}</p>
      <h2 className="ds-s-title">{text(language, 'Ce qui a ', 'What ')}<em>{text(language, 'marché.', 'worked.')}</em></h2>
      {list(recap.wins, ratio)}
    </> });
    const top = recap.improved[0];
    if (top) slides.push({ key: 'improved', body: <>
      <p className="ds-s-kicker">{text(language, 'En progrès', 'Improving')}</p>
      <h2 className="ds-s-title">{top.name} {text(language, 'a fait ', 'gained ')}<em>{signed(top.delta ?? 0)} {text(language, 'points.', 'points.')}</em></h2>
      <RingScore score={top.score} label={text(language, 'score', 'score')} />
      {recap.improved.length > 1 && <p className="ds-s-copy">{text(language, 'Aussi en hausse : ', 'Also up: ')}{recap.improved.slice(1).map((i) => `${i.name} (${signed(i.delta ?? 0)})`).join(', ')}.</p>}
    </> });
    if (recap.watch.length > 0) slides.push({ key: 'watch', body: <>
      <p className="ds-s-kicker">{text(language, 'À surveiller', 'Watch')}</p>
      <h2 className="ds-s-title">{text(language, 'Ce qui a ', 'What got ')}<em>{text(language, 'coincé.', 'stuck.')}</em></h2>
      {list(recap.watch, ratio, true)}
    </> });
    const s = recap.signature;
    if (s) slides.push({ key: 'signature', body: <>
      <p className="ds-s-kicker">{text(language, 'Signature', 'Signature')}</p>
      <h2 className="ds-s-title">
        {s.kind === 'streak'
          ? <>{text(language, 'Tu ne lâches pas ', 'You keep up ')}<em>{s.name}.</em></>
          : <>{text(language, 'Ton meilleur score : ', 'Your best score: ')}<em>{s.name}.</em></>}
      </h2>
      <div className="ds-fact">
        <small>{s.kind === 'streak' ? text(language, 'Série en cours', 'Running streak') : text(language, 'Meilleur score', 'Best score')}</small>
        <b>{s.kind === 'streak' ? `${s.value} ${unitWord(s.cadence, s.value, language)} ${text(language, 'd’affilée', 'in a row')}` : `${s.value} %`}</b>
      </div>
    </> });
    if (rich) slides.push({ key: 'all', body: <>
      <p className="ds-s-kicker">{text(language, 'Tout le détail', 'Full breakdown')}</p>
      <h2 className="ds-s-title">{text(language, 'Objectif par ', 'Objective by ')}<em>{text(language, 'objectif.', 'objective.')}</em></h2>
      {list(recap.items, ratio)}
    </> });
    slides.push({ key: 'next', body: <>
      <p className="ds-s-kicker">{text(language, 'Pour la suite', 'Up next')}</p>
      {attention.length === 0
        ? <><h2 className="ds-s-title">{text(language, 'Rien d’urgent. ', 'Nothing urgent. ')}<em>{text(language, 'Garde le cap.', 'Keep going.')}</em></h2></>
        : <><h2 className="ds-s-title">{text(language, 'Garde un œil ', 'Keep an eye ')}<em>{text(language, 'là-dessus.', 'on these.')}</em></h2>
            <ul className="ds-s-list is-watch">{attention.map((o) => <li key={o.id}>{glyph(o.categoryId, o.name)}<span>{o.name}</span><em>{statusLabel(o.status, language)}</em></li>)}</ul></>}
    </> });
  }

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const params = new URLSearchParams();
    new FormData(event.currentTarget).forEach((value, key) => params.append(key, String(value)));
    for (const [id, v] of Object.entries(choices)) if (v) params.set(`choice_${id}`, v);
    try {
      await postForm('/api/objectives/reflection', params);
      setStatus({ kind: 'saved', msg: text(language, 'Réflexion enregistrée.', 'Reflection saved.') });
      await onSaved();
    } catch (e) {
      setStatus({ kind: 'error', msg: e instanceof Error ? e.message : String(e) });
    }
  };
  const choiceItems = full ? recap.items : [];
  slides.push({ key: 'reflect', form: true, body: (
    <form className="ds-form" onSubmit={submit} aria-label={text(language, 'Réflexion', 'Reflection')}>
      <input type="hidden" name="cadence" value={recap.cadence} />
      <input type="hidden" name="start" value={recap.start} />
      <div>
        <p className="ds-s-kicker">{text(language, 'Réflexion · facultative', 'Reflection · optional')}</p>
        <h2 className="ds-s-title">{text(language, 'Et pour la ', 'And ')}<em>{text(language, 'suite ?', 'next?')}</em></h2>
      </div>
      <label className="ds-field"><span>{text(language, 'Qu’est-ce qui a marché ?', 'What worked?')}</span><textarea name="worked" rows={2} defaultValue={recap.reflection.worked} maxLength={1000} /></label>
      <label className="ds-field"><span>{text(language, 'Qu’est-ce qui a bloqué ?', 'What got in the way?')}</span><textarea name="blocked" rows={2} defaultValue={recap.reflection.blocked} maxLength={1000} /></label>
      {choiceItems.length > 0 && (
        <div className="ds-field">
          <span>{text(language, 'Pour la prochaine période', 'For next period')}</span>
          <ul className="ds-story-choices">
            {choiceItems.map((i) => {
              const key = String(i.objectiveId);
              return (
                <li key={key}>
                  <span>{i.name}</span>
                  <Seg label={i.name} value={(choices[key] ?? '') as '' | 'keep' | 'adjust' | 'pause'}
                    onChange={(v) => setChoices({ ...choices, [key]: choices[key] === v ? '' : v })} options={[
                      ['keep', text(language, 'Garder', 'Keep')], ['adjust', text(language, 'Ajuster', 'Adjust')], ['pause', text(language, 'Pause', 'Pause')],
                    ]} />
                </li>
              );
            })}
          </ul>
        </div>
      )}
      <label className="ds-field"><span>{text(language, 'Une note sur un objectif marquant', 'A note on a standout objective')}</span><textarea name="note" rows={2} defaultValue={recap.reflection.note} maxLength={1000} /></label>
      <button type="submit" className="ds-btn is-wide is-save">{text(language, 'Enregistrer la réflexion', 'Save reflection')}</button>
      <p className="form-status" data-kind={status.kind} role="status">{status.msg}</p>
    </form>
  ) });

  const last = slides.length - 1;
  const i = Math.min(index, last);
  const slide = slides[i];
  const go = (to: number) => setIndex(Math.max(0, Math.min(last, to)));

  const onKey = (event: KeyboardEvent<HTMLDivElement>) => {
    const typing = (event.target as HTMLElement).closest('textarea, input, [role="radiogroup"]');
    if (event.key === 'Escape') { event.preventDefault(); onClose(); return; }
    if (!typing && event.key === 'ArrowRight') { event.preventDefault(); go(i + 1); }
    if (!typing && event.key === 'ArrowLeft') { event.preventDefault(); go(i - 1); }
    if (event.key === 'Tab' && root.current) {
      const focusable = [...root.current.querySelectorAll<HTMLElement>('button:not(:disabled), textarea, input:not([type="hidden"])')];
      const first = focusable[0], end = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) { event.preventDefault(); end?.focus(); }
      else if (!event.shiftKey && document.activeElement === end) { event.preventDefault(); first?.focus(); }
    }
  };

  return createPortal(
    <div ref={root} className="ds-story" role="dialog" aria-modal="true" aria-label={recapTitle(recap, language)} onKeyDown={onKey}>
      <div className="ds-story-frame">
        <ol className="ds-story-bars" aria-hidden="true">{slides.map((s, k) => <li key={s.key} data-on={k <= i || undefined} />)}</ol>
        <div className="ds-story-top">
          <span>{recapTitle(recap, language)} · {range(recap.start, recap.end, language)}</span>
          <button ref={closeBtn} type="button" aria-label={text(language, 'Fermer', 'Close')} onClick={onClose}><Icon d={CLOSE} /></button>
        </div>
        <section key={slide.key} className={`ds-slide${slide.form ? ' is-form' : ''}`} aria-live="polite" aria-label={`${i + 1} / ${slides.length}`}>
          {slide.body}
        </section>
        <div className="ds-story-ctl">
          <button type="button" className="is-back" aria-label={text(language, 'Précédent', 'Previous')} disabled={i === 0} onClick={() => go(i - 1)}><Icon d={BACK} /></button>
          {i < last
            ? <button type="button" className="is-next" onClick={() => go(i + 1)}>{text(language, 'Suivant', 'Next')}</button>
            : <button type="button" className="is-next" onClick={onClose}>{text(language, 'Terminer', 'Done')}</button>}
        </div>
      </div>
    </div>,
    document.body,
  );
}

