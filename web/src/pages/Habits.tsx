import { BackLink, Link, PageState } from '../chrome';
import { ApiForm, SortableList } from '../forms';
import { formatNumber } from '../chart';
import { useResource, useTitle } from '../hooks';

type Habit = {
  id: number; name: string; criterion: string; position: number; activeFrom: string; activeUntil: string;
  derivedMeasurementId: number | null; derivedOp: string; derivedThreshold: number | null;
};
type Option = { value: string; label: string };
type HabitsData = {
  habits: Habit[]; today: string; nextPosition: number;
  linkCandidates: { id: number; label: string }[]; derivedOps: Option[];
};

export function HabitsPage() {
  useTitle('Habitudes');
  const { data, error, reload } = useResource<HabitsData>('/api/habits');
  if (!data) return <PageState error={error} narrow={false} />;
  const opLabel = (op: string) => data.derivedOps.find((o) => o.value === op)?.label ?? op;

  return (
    <main id="main" className="page">
      <BackLink />
      <div className="section-heading">
        <div><h1>Habitudes</h1></div>
        <a className="text-link" href="/export.csv" download>Exporter en CSV</a>
      </div>

      <section className="settings-section">
        <h2>Nouvelle habitude</h2>
        <ApiForm action="/api/habits" className="habit-form new-habit" onDone={reload} reset aria-label="Nouvelle habitude">
          <label>Nom<input name="name" required maxLength={80} /></label>
          <label className="wide">Critère de réussite<input name="criterion" maxLength={200} placeholder="Optionnel" /></label>
          <input type="hidden" name="position" value={data.nextPosition} />
          <label>Active dès<input name="active_from" type="date" defaultValue={data.today} required /></label>
          <button type="submit" data-done="Habitude ajoutée">Ajouter</button>
        </ApiForm>
      </section>

      <section className="settings-section">
        <div className="order-toolbar">
          <div>
            <h2>Habitudes existantes</h2>
            <p className="hint">Glisse la poignée pour changer l’ordre. Il est enregistré dès que tu lâches.</p>
          </div>
        </div>
        <SortableList items={data.habits} endpoint="/api/habits/reorder" onSaved={reload}>
          {(habit, handle) => {
            const derived = habit.derivedMeasurementId != null;
            return (
              <ApiForm action="/api/habits" className="habit-form sortable-habit" onDone={reload} aria-label={habit.name}>
                {handle}
                <input type="hidden" name="id" value={habit.id} />
                <label>Nom<input name="name" defaultValue={habit.name} required maxLength={80} /></label>
                <label className="wide">Critère de réussite<input name="criterion" defaultValue={habit.criterion} maxLength={200} /></label>
                <button type="submit">Enregistrer</button>
                <details className="habit-advanced" data-archived={habit.activeUntil ? '' : undefined}>
                  <summary>Dates et archivage{habit.activeUntil && ` · archivée le ${habit.activeUntil}`}</summary>
                  <div className="habit-advanced-body">
                    <label>Active dès<input name="active_from" type="date" defaultValue={habit.activeFrom} required /></label>
                    <label>Archivée le<input name="active_until" type="date" defaultValue={habit.activeUntil} /></label>
                    {habit.activeUntil ? (
                      <button type="submit" className="secondary" data-action="/api/habits/reactivate" data-done="Habitude réactivée" formNoValidate>Réactiver</button>
                    ) : (
                      <button type="submit" className="secondary" data-action="/api/habits/archive" data-done="Habitude archivée" formNoValidate>Archiver aujourd’hui</button>
                    )}
                  </div>
                </details>
                <details className="habit-advanced" open={derived || undefined}>
                  <summary>Lier à une mesure{derived && ` · ${opLabel(habit.derivedOp)} ${formatNumber(habit.derivedThreshold ?? 0)}`}</summary>
                  <div className="habit-advanced-body">
                    <label>Mesure<select name="derived_measurement_id" defaultValue={habit.derivedMeasurementId ?? ''}>
                      <option value="">— Non liée —</option>
                      {data.linkCandidates.map((c) => <option key={c.id} value={c.id}>{c.label}</option>)}
                    </select></label>
                    <label>Opérateur<select name="derived_op" defaultValue={derived ? habit.derivedOp : '<='}>
                      {data.derivedOps.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
                    </select></label>
                    <label>Seuil<input name="derived_threshold" type="number" step="any" inputMode="decimal" defaultValue={derived ? habit.derivedThreshold ?? 0 : 0} placeholder="0" /></label>
                  </div>
                  <p className="hint">L’habitude disparaît de la Journée. Elle est marquée réussie quand la valeur enregistrée satisfait le critère. Pour qu’un champ vide compte, la mesure doit avoir une valeur par défaut.</p>
                </details>
              </ApiForm>
            );
          }}
        </SortableList>
        {data.habits.length === 0 && <p className="empty">Aucune habitude pour le moment.</p>}
        <p className="hint">Ouvre « Dates et archivage » pour modifier la période. Un changement de sens doit devenir une nouvelle habitude. Les mesures se gèrent dans <Link href="/app/measurements">Mesures</Link>.</p>
      </section>
    </main>
  );
}
