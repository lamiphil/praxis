import { Chart, formatNumber, type Series } from '../chart';
import { Chevron, Link, PageState } from '../chrome';
import { useQuery, useResource, useTitle } from '../hooks';
import { navigate, useLocation } from '../router';

type Summary = { key: string; name: string; average: string; days: number; targetLabel: string; archived: boolean; archivedOn: string };
type Trends = {
  summaries: Summary[]; rating: Summary | null; range: number; showArchived: boolean; ranges: { days: number; current: boolean }[];
  data: { dates: string[]; measurements: (Series & { archived: boolean })[]; rating?: { values: (number | null)[] } };
};

const RATING_SCALE = [1, 2, 3, 5, 8, 13];

export function TrendsPage() {
  useTitle('Tendances');
  const query = useQuery(useLocation());
  const range = query.get('range') ?? '';
  const archived = query.get('archived') === '1';
  const { data, error } = useResource<Trends>(`/api/trends?range=${encodeURIComponent(range)}${archived ? '&archived=1' : ''}`);
  if (!data) return <PageState error={error} narrow={false} />;

  const href = (days: number, withArchived: boolean) => `/app/trends?range=${days}${withArchived ? '&archived=1' : ''}`;
  const { dates } = data.data;
  const rating: Series | null = data.data.rating ? {
    key: '__rating__', name: 'Note', unit: '', integer: true, kind: 'scale', scale: RATING_SCALE,
    min: 1, max: 13, targetMin: null, targetMax: null, values: data.data.rating.values,
  } : null;
  const byKey = new Map(data.data.measurements.map((m) => [m.key, m]));
  const empty = data.summaries.length === 0 && !data.rating;

  const card = (s: Summary, series: Series, label: string, goal: string) => (
    <section key={s.key} className={`trend-card${s.archived ? ' is-archived' : ''}${s.key === 'rating' ? ' is-wide' : ''}`} aria-labelledby={`chart-${s.key}-title`}>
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
          <div className="trend-grid">
          {data.rating && rating && card({ ...data.rating, key: 'rating', name: 'Ta journée' }, rating, 'Note de la journée', '1 à 13')}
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
                    {rating && <th>Note</th>}
                    {data.data.measurements.map((m) => <th key={m.key}>{m.name}{m.archived && ' (archivée)'}</th>)}
                  </tr>
                </thead>
                <tbody>
                  {dates.map((date, i) => ({ date, i })).reverse().map(({ date, i }) => (
                    <tr key={date}>
                      <td>{date}</td>
                      {rating && <td>{rating.values[i] ?? '—'}</td>}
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
