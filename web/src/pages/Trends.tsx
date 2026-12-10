import { Chart, formatNumber, type Series } from '../chart';
import { Link, PageState } from '../chrome';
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

  return (
    <main id="main" className="page trends-page">
      <section className="section-heading">
        <div>
          <p className="eyebrow">{data.range} DERNIERS JOURS</p>
          <h1>Tendances</h1>
          <p className="muted">Les jours sans donnée restent vides et ne comptent pas dans les moyennes.</p>
        </div>
        <div className="trends-controls">
          <div className="range-switch" role="group" aria-label="Plage de temps">
            {data.ranges.map((r) => r.current
              ? <span key={r.days} className="range-current" aria-current="true">{r.days} j</span>
              : <Link key={r.days} href={href(r.days, data.showArchived)}>{r.days} j</Link>)}
          </div>
          <button type="button" className="archived-toggle" aria-pressed={data.showArchived} onClick={() => navigate(href(data.range, !data.showArchived))}>
            {data.showArchived ? '✓ Mesures archivées incluses' : 'Inclure les mesures archivées'}
          </button>
        </div>
      </section>

      {empty ? (
        <p className="empty">Aucune donnée pour cette période. Ajoute une mesure dans <Link href="/app/measurements">Mesures</Link> ou note la journée.</p>
      ) : (
        <>
          {data.rating && rating && (
            <>
              <div className="summary-grid">
                <article className="summary-card">
                  <span>{data.rating.name} (moyenne)</span>
                  <strong>{data.rating.average}</strong>
                  <small>{data.rating.days} jour(s) enregistré(s)</small>
                </article>
              </div>
              <section className="chart-card" aria-labelledby="chart-rating-title">
                <div className="chart-heading">
                  <div>
                    <p className="eyebrow">JOURNÉE</p>
                    <h2 id="chart-rating-title">{data.rating.name}</h2>
                  </div>
                  <span className="goal-key">1 = très difficile · 13 = excellente</span>
                </div>
                <Chart series={rating} dates={dates} label="Note de la journée" />
              </section>
            </>
          )}

          {data.summaries.length > 0 && (
            <>
              <div className="summary-grid">
                {data.summaries.map((s) => (
                  <article key={s.key} className={`summary-card${s.archived ? ' is-archived' : ''}`}>
                    <span>{s.name} (moyenne)</span>
                    <strong>{s.average}</strong>
                    <small>
                      {s.days} jour(s) enregistré(s){s.targetLabel && ` · ${s.targetLabel}`}
                      {s.archived && ` · archivée${s.archivedOn ? ` le ${s.archivedOn}` : ''}`}
                    </small>
                  </article>
                ))}
              </div>
              {data.summaries.map((s) => {
                const series = byKey.get(s.key);
                return series ? (
                  <section key={s.key} className={`chart-card${s.archived ? ' is-archived' : ''}`} aria-labelledby={`chart-${s.key}-title`}>
                    <div className="chart-heading">
                      <div>
                        <p className="eyebrow">MESURE{s.archived && ' ARCHIVÉE'}</p>
                        <h2 id={`chart-${s.key}-title`}>{s.name}</h2>
                      </div>
                      {s.targetLabel && <span className="goal-key">{s.targetLabel}</span>}
                    </div>
                    <Chart series={series} dates={dates} label={`${s.name} des ${data.range} derniers jours`} />
                  </section>
                ) : null;
              })}
            </>
          )}

          <details className="data-details">
            <summary>Voir les valeurs exactes</summary>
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
    </main>
  );
}
