import { Chart, formatNumber, type Series } from '../chart';
import { Chevron, Link, PageState } from '../chrome';
import { useQuery, useResource, useTitle } from '../hooks';
import { navigate, useLocation } from '../router';
import { useCategories } from '../categories';
import type { Category } from '../api';
import { text, useLanguage } from '../i18n';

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
  const { language } = useLanguage();
  useTitle(text(language, 'Tendances', 'Trends'));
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
    <section key={s.key} className={`ds-card tr-card${s.archived ? ' is-archived' : ''}`} aria-labelledby={`chart-${s.key}-title`}>
      <div className="tr-card-head">
        <span className="ds-row-main">
          <h2 id={`chart-${s.key}-title`} className="ds-row-title">{s.name}</h2>
          <span className="ds-meta">
            {s.days} {text(language, 'j sur', 'days of')} {data.range}{goal && ` · ${goal}`}{s.archived && ` · ${text(language, 'archivée', 'archived')}`}
          </span>
        </span>
        <strong className="tr-avg" title={text(language, 'Moyenne', 'Average')}>{s.average}</strong>
      </div>
      <Chart series={series} dates={dates} label={label} language={language} />
    </section>
  );

  return (
    <main id="main" className="set-page trends-page">
      <header className="ds-head">
        <div>
          <p className="ds-eyebrow">{data.range} {text(language, 'derniers jours', 'last days')}</p>
          <h1 className="ds-title">{text(language, 'Tendances', 'Trends')}</h1>
        </div>
        <nav className="ds-seg is-compact" aria-label={text(language, 'Plage de temps', 'Time range')}>
          {data.ranges.map((r) => (
            <Link key={r.days} href={href(r.days, data.showArchived)} aria-current={r.current ? 'page' : undefined}>{r.days} {text(language, 'j', 'd')}</Link>
          ))}
        </nav>
      </header>

      {empty ? (
        <div className="ds-empty"><p>{text(language, 'Rien à afficher pour cette période.', 'Nothing to show for this period.')}</p></div>
      ) : (
        <>
          <GoalList goals={data.goals} follows={data.follows} range={data.range} categories={categories.data?.categories ?? []} language={language} />
          {data.summaries.length > 0 && <div className="ds-section"><h2>{text(language, 'Mesures et ressenti', 'Measurements and feelings')}</h2></div>}
          <div className="tr-grid">
          {data.summaries.map((s) => {
            const series = byKey.get(s.key);
            return series ? card(s, series, `${s.name} des ${data.range} derniers jours`, s.targetLabel) : null;
          })}
          </div>

          <details className="data-details">
            <summary>{text(language, 'Valeurs exactes', 'Exact values')}<Chevron /></summary>
            <div className="table-scroll">
              <table>
                <thead>
                  <tr>
                    <th>{text(language, 'Date', 'Date')}</th>
                    {data.data.measurements.map((m) => <th key={m.key}>{m.name}{m.archived && ` (${text(language, 'archivée', 'archived')})`}</th>)}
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
      <button type="button" className="ds-btn ds-btn-ghost tr-archived archived-toggle" aria-pressed={data.showArchived} onClick={() => navigate(href(data.range, !data.showArchived))}>
        {data.showArchived ? text(language, 'Masquer les archivées', 'Hide archived') : text(language, 'Afficher les archivées', 'Show archived')}
      </button>
    </main>
  );
}

const UNIT: Record<Goal['period'], [string, string, string, string]> = {
  day: ['jour', 'jours', 'day', 'days'], week: ['sem.', 'sem.', 'week', 'weeks'], month: ['mois', 'mois', 'month', 'months'],
};
const PERIOD_NOW: Record<Goal['period'], [string, string]> = { day: ['', ''], week: ['cette sem.', 'this week'], month: ['ce mois', 'this month'] };

function streakText(g: Goal, language: 'fr' | 'en') {
  const [fo, fm, eo, em] = UNIT[g.period];
  return `${g.streak} ${text(language, g.streak > 1 ? fm : fo, g.streak > 1 ? em : eo)}`;
}

// Per-goal success over the range, judged in each goal's own period, and
// the current streak in that unit. Suivis only show how often they happened.
function GoalList({ goals, follows, range, categories, language }: { goals: Goal[]; follows: Follow[]; range: number; categories: Category[]; language: 'fr' | 'en' }) {
  const color = (id: number | null) => categories.find((x) => x.id === id)?.color;
  if (goals.length === 0 && follows.length === 0) return null;
  return (
    <div className="tr-goals">
      {goals.length > 0 && (
        <section aria-labelledby="goals-title">
          <div className="ds-section"><h2 id="goals-title">{text(language, 'Habitudes', 'Habits')}</h2><span className="ds-count">{range} {text(language, 'j', 'days')}</span></div>
          <ul className="ds-card tr-list">
            {goals.map((g) => (
              <li key={g.id} className="tr-goal" data-color={color(g.categoryId)}>
                <span className="ds-row">
                  <span className="ds-dot" />
                  <span className="ds-row-main">
                    <span className="ds-row-title">{g.name}</span>
                    {g.period !== 'day' && <span className="ds-meta">{g.target}×/{g.period === 'week' ? text(language, 'sem.', 'wk') : text(language, 'mois', 'mo')}</span>}
                  </span>
                  <span className="tr-rate">
                    {g.rate < 0 ? '—' : <>{g.rate}<small>%</small></>}
                    <span className="visually-hidden">{g.rate < 0 ? text(language, ' pas encore jugé', ' not yet assessed') : ` (${g.reached} ${text(language, 'sur', 'of')} ${g.judged})`}</span>
                  </span>
                </span>
                <span className="ds-track tr-track" data-p={g.rate < 0 ? undefined : Math.round(g.rate / 5) * 5} aria-hidden="true"><b /></span>
                <span className="ds-foot">
                  <span>{g.streak > 0 ? `${text(language, 'série', 'streak')} ${streakText(g, language)}` : text(language, 'pas de série', 'no streak')}</span>
                  {g.period !== 'day' && <span className="ds-num">{g.current}/{g.target} {text(language, ...PERIOD_NOW[g.period])}</span>}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {follows.length > 0 && (
        <section aria-labelledby="follows-title">
          <div className="ds-section"><h2 id="follows-title">{text(language, 'Suivis', 'Tracking')}</h2><span className="ds-count">{text(language, 'hors score', 'not scored')}</span></div>
          <ul className="ds-card tr-list">
            {follows.map((f) => (
              <li key={f.id} className="ds-row" data-color={color(f.categoryId)}>
                <span className="ds-dot" />
                <span className="ds-row-main ds-row-title">{f.name}</span>
                <span className="ds-meta ds-num">{f.done} {text(language, 'j sur', 'of')} {f.saved}<span className="visually-hidden"> {text(language, 'jours enregistrés', 'saved days')}</span></span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
