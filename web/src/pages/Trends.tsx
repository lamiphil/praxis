import { Chart, formatNumber, type Series } from '../chart';
import { Chevron, Link, PageState } from '../chrome';
import { useQuery, useResource, useTitle } from '../hooks';
import { navigate, useLocation } from '../router';
import { CatBadge, useCategories } from '../categories';
import type { Category } from '../api';

type Summary = { key: string; name: string; average: string; days: number; targetLabel: string; archived: boolean; archivedOn: string };
type Goal = {
  id: number; name: string; categoryId: number | null; period: 'day' | 'week' | 'month'; target: number;
  reached: number; judged: number; rate: number; streak: number; current: number;
};
type Follow = { id: number; name: string; categoryId: number | null; done: number; saved: number };
type Trends = {
  goals: Goal[]; follows: Follow[];
  summaries: Summary[]; range: number; showArchived: boolean; ranges: { days: number; current: boolean }[];
  data: { dates: string[]; measurements: (Series & { archived: boolean })[] };
};

export function TrendsPage() {
  useTitle('Tendances');
  const query = useQuery(useLocation());
  const range = query.get('range') ?? '';
  const archived = query.get('archived') === '1';
  const categories = useCategories();
  const { data, error } = useResource<Trends>(`/api/trends?range=${encodeURIComponent(range)}${archived ? '&archived=1' : ''}`);
  if (!data) return <PageState error={error} narrow={false} />;

  const href = (days: number, withArchived: boolean) => `/trends?range=${days}${withArchived ? '&archived=1' : ''}`;
  const { dates } = data.data;
  const byKey = new Map(data.data.measurements.map((m) => [m.key, m]));
  const empty = data.summaries.length === 0 && data.goals.length === 0 && data.follows.length === 0;

  const card = (s: Summary, series: Series, label: string, goal: string) => (
    <section key={s.key} className={`trend-card${s.archived ? ' is-archived' : ''}`} aria-labelledby={`chart-${s.key}-title`}>
      <div className="trend-head">
        <h2 id={`chart-${s.key}-title`}>{s.name}</h2>
        <strong className="trend-avg" title="Moyenne">{s.average}</strong>
      </div>
      <p className="trend-sub">
        {s.days} j sur {data.range}{goal && ` · ${goal}`}{s.archived && ' · archivée'}
      </p>
      <Chart series={series} dates={dates} label={label} />
    </section>
  );

  return (
    <main id="main" className="set-page trends-page">
      <div className="set-head">
        <h1>Tendances</h1>
        <nav className="px-segments trend-range" aria-label="Plage de temps">
          {data.ranges.map((r) => (
            <Link key={r.days} href={href(r.days, data.showArchived)} aria-current={r.current ? 'page' : undefined}>{r.days} j</Link>
          ))}
        </nav>
      </div>

      {empty ? (
        <p className="set-empty">Rien à afficher pour cette période.</p>
      ) : (
        <>
          <GoalList goals={data.goals} follows={data.follows} range={data.range} categories={categories.data?.categories ?? []} />
          <div className="trend-grid">
          {data.summaries.map((s) => {
            const series = byKey.get(s.key);
            return series ? card(s, series, `${s.name} des ${data.range} derniers jours`, s.targetLabel) : null;
          })}
          </div>

          <details className="data-details">
            <summary>Valeurs exactes<Chevron /></summary>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>Date</th>
                    {data.data.measurements.map((m) => <th key={m.key}>{m.name}{m.archived && ' (archivée)'}</th>)}
                  </tr>
                </thead>
                <tbody>
                  {dates.map((date, i) => ({ date, i })).reverse().map(({ date, i }) => (
                    <tr key={date}>
                      <td>{date}</td>
                      {data.data.measurements.map((m) => {
                        const v = m.values[i];
                        return <td key={m.key}>{v == null ? '—' : m.unit ? `${formatNumber(v)} ${m.unit}` : formatNumber(v)}</td>;
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </details>
        </>
      )}
      <button type="button" className="set-link archived-toggle" aria-pressed={data.showArchived} onClick={() => navigate(href(data.range, !data.showArchived))}>
        {data.showArchived ? 'Masquer les archivées' : 'Afficher les archivées'}
      </button>
    </main>
  );
}

const UNIT: Record<Goal['period'], [string, string]> = { day: ['jour', 'jours'], week: ['semaine', 'semaines'], month: ['mois', 'mois'] };
const PERIOD_NOW: Record<Goal['period'], string> = { day: '', week: 'cette sem.', month: 'ce mois' };

function streakText(g: Goal) {
  const [one, many] = UNIT[g.period];
  return `${g.streak} ${g.streak > 1 ? many : one}`;
}

// Per-goal success over the range, judged in each goal's own period, and
// the current streak in that unit. Suivis only show how often they happened.
function GoalList({ goals, follows, range, categories }: { goals: Goal[]; follows: Follow[]; range: number; categories: Category[] }) {
  const badge = (id: number | null) => {
    const c = categories.find((x) => x.id === id);
    return c ? <CatBadge c={c} small /> : null;
  };
  if (goals.length === 0 && follows.length === 0) return null;
  return (
    <div className="goal-lists">
      {goals.length > 0 && (
        <section className="goal-card" aria-labelledby="goals-title">
          <div className="trend-head">
            <h2 id="goals-title">Objectifs</h2>
            <span className="trend-sub">{range} j · série</span>
          </div>
          <ul className="goal-rows">
            {goals.map((g) => (
              <li key={g.id} className="goal-row">
                <span className="goal-name">
                  {badge(g.categoryId)}
                  <span>{g.name}</span>
                  {g.period !== 'day' && <span className="goal-freq">{g.target}×/{g.period === 'week' ? 'sem.' : 'mois'}</span>}
                </span>
                <span className="goal-bar" aria-hidden="true"><span data-rate={g.rate < 0 ? undefined : Math.round(g.rate / 10)} /></span>
                <span className="goal-rate">
                  {g.rate < 0 ? '—' : `${g.rate} %`}
                  <span className="visually-hidden">{g.rate < 0 ? ' pas encore jugé' : ` (${g.reached} sur ${g.judged})`}</span>
                </span>
                <span className="goal-streak" data-zero={g.streak === 0 || undefined}>
                  {streakText(g)}
                  {g.period !== 'day' && <span className="goal-now">{g.current}/{g.target} {PERIOD_NOW[g.period]}</span>}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {follows.length > 0 && (
        <section className="goal-card is-follows" aria-labelledby="follows-title">
          <div className="trend-head">
            <h2 id="follows-title">Suivis</h2>
            <span className="trend-sub">hors score</span>
          </div>
          <ul className="goal-rows">
            {follows.map((f) => (
              <li key={f.id} className="goal-row">
                <span className="goal-name">{badge(f.categoryId)}<span>{f.name}</span></span>
                <span className="goal-rate is-plain">{f.done} j<span className="visually-hidden"> sur {f.saved} jours enregistrés</span></span>
                <span className="goal-streak is-plain">sur {f.saved}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
