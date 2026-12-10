import { BackLink, Link, PageState } from '../chrome';
import { ApiForm, SortableList } from '../forms';
import { useResource, useTitle } from '../hooks';

export type MeasurementView = {
  id: number; key: string; name: string; unit: string; hint: string; scaleList: string;
  step: string; min: string; max: string; targetMin: string; targetMax: string; defaultValue: string;
  archived: boolean; valueCount: number; steps: { value: string; label: string; selected: boolean }[] | null;
  hasCustomMin: boolean; hasCustomMax: boolean;
};

function MeasurementFields({ m }: { m: MeasurementView }) {
  const step = (m.steps ?? []).find((s) => s.selected)?.value ?? m.step;
  return (
    <>
      <label className="wide">Nom<input name="name" defaultValue={m.name} required maxLength={80} /></label>
      <label>Unité<input name="unit" defaultValue={m.unit} maxLength={20} placeholder="h, km…" /></label>
      <label>Précision<select name="step" defaultValue={step}>
        {(m.steps ?? []).map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
      </select></label>
      <label>Objectif min.<input name="target_min" defaultValue={m.targetMin} inputMode="decimal" placeholder="Aucun" /></label>
      <label>Objectif max.<input name="target_max" defaultValue={m.targetMax} inputMode="decimal" placeholder="Aucun" /></label>
      <label title="Valeur enregistrée quand tu laisses le champ vide. Elle apparait aussi comme indication dans l’input.">Valeur par défaut<input name="default_value" defaultValue={m.defaultValue} inputMode="decimal" placeholder="Aucune" /></label>
      <label className="wide">Aide<input name="hint" defaultValue={m.hint} maxLength={200} placeholder="Optionnel" /></label>
      <details className="advanced-fields" open={m.hasCustomMin || m.hasCustomMax || undefined}>
        <summary>Options avancées</summary>
        <div className="advanced-fields-grid">
          <label>Minimum<input name="min" defaultValue={m.min} inputMode="decimal" placeholder="0" /></label>
          <label>Maximum<input name="max" defaultValue={m.max} inputMode="decimal" placeholder="Aucun" /></label>
        </div>
        <p className="hint">Bornes dures pour la saisie et la validation. Laisse vide pour accepter toute valeur positive.</p>
      </details>
    </>
  );
}

// Shared by Mesures and Échelles: archive, key, delete (only while empty), save.
export function RowActions({ m, deleteAction }: { m: MeasurementView; deleteAction: string }) {
  return (
    <div className="measurement-actions">
      <small className="muted">Clé <code>{m.key}</code> · {m.valueCount} valeur(s)</small>
      {m.valueCount === 0 && <button className="secondary" type="submit" data-action={deleteAction} data-done="Supprimée" formNoValidate>Supprimer</button>}
      <button type="submit">Enregistrer</button>
    </div>
  );
}

export const ArchivedField = ({ m }: { m: MeasurementView }) => (
  <label className="check-field"><input type="checkbox" name="archived" defaultChecked={m.archived} /> Archivée</label>
);

export function MeasurementsPage() {
  useTitle('Mesures');
  const { data, error, reload } = useResource<{ measurements: MeasurementView[]; new: MeasurementView }>('/api/measurements');
  if (!data) return <PageState error={error} narrow={false} />;
  return (
    <main id="main" className="page">
      <BackLink />
      <div className="section-heading">
        <div>
          <h1>Mesures</h1>
          <p className="hint">Valeurs continues du jour (sommeil, cafés, poids…). Pour une valeur choisie dans une liste fixe (ex. Fibonacci 1, 2, 3, 5, 8, 13), utilise plutôt <Link href="/app/scales">Échelles</Link>.</p>
        </div>
        <a className="text-link" href="/measurements.csv" download>Exporter les mesures en CSV</a>
      </div>

      <section className="settings-section">
        <h2>Nouvelle mesure</h2>
        <ApiForm action="/api/measurements" className="habit-form measurement-form" onDone={reload} reset aria-label="Nouvelle mesure">
          <div className="measurement-fields"><MeasurementFields m={data.new} /></div>
          <div className="measurement-actions"><button type="submit" data-done="Mesure ajoutée">Ajouter</button></div>
        </ApiForm>
      </section>

      <section className="settings-section">
        <div className="order-toolbar">
          <div>
            <h2>Mesures existantes</h2>
            <p className="hint">Glisse la poignée pour changer l’ordre. Il est enregistré dès que tu lâches.</p>
          </div>
        </div>
        <SortableList items={data.measurements} endpoint="/api/measurements/reorder" onSaved={reload}>
          {(m, handle) => (
            <ApiForm action="/api/measurements" className={`habit-form measurement-form sortable-habit${m.archived ? ' archived' : ''}`} onDone={reload} aria-label={m.name}>
              {handle}
              <input type="hidden" name="id" value={m.id} />
              <div className="measurement-fields">
                <MeasurementFields m={m} />
                <ArchivedField m={m} />
              </div>
              <RowActions m={m} deleteAction="/api/measurements/delete" />
            </ApiForm>
          )}
        </SortableList>
        {data.measurements.length === 0 && <p className="empty">Aucune mesure pour le moment.</p>}
        <p className="hint">Une mesure avec des valeurs ne peut qu’être archivée. Elle disparaît alors de la saisie et des tendances, mais reste dans l’export.</p>
      </section>
    </main>
  );
}
