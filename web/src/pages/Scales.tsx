import { BackLink, Link, PageState } from '../chrome';
import { ApiForm, SortableList } from '../forms';
import { useResource, useTitle } from '../hooks';
import { ArchivedField, RowActions, type MeasurementView } from './Measurements';

function ScaleFields({ m }: { m: MeasurementView }) {
  return (
    <>
      <label className="wide">Nom<input name="name" defaultValue={m.name} required maxLength={80} placeholder="ex. Note de la journée" /></label>
      <label className="wide">Valeurs<input name="scale_values" defaultValue={m.scaleList} inputMode="decimal" placeholder="ex. 1, 2, 3, 5, 8, 13" maxLength={200} /></label>
      <label className="wide">Aide<input name="hint" defaultValue={m.hint} maxLength={200} placeholder="Optionnel" /></label>
      <details className="advanced-fields">
        <summary>Générer la liste à partir d’une plage</summary>
        <div className="advanced-fields-grid">
          <label>Minimum<input name="range_min" inputMode="decimal" placeholder="ex. 1" /></label>
          <label>Pas<input name="range_step" inputMode="decimal" placeholder="ex. 1" /></label>
          <label>Maximum<input name="range_max" inputMode="decimal" placeholder="ex. 10" /></label>
        </div>
        <p className="hint">Alternative au champ Valeurs : la plage est expansée au moment d’enregistrer (ex. 1, 1, 10 → 1, 2, 3, …, 10). Laisse ces trois champs vides si tu remplis Valeurs.</p>
      </details>
      <p className="hint field-hint">Sépare les valeurs par des virgules (ex. <code>1, 2, 3, 5, 8, 13</code>). Si tu préfères une plage régulière, ouvre « Générer la liste à partir d’une plage » et laisse ce champ vide.</p>
      <label>Objectif min.<input name="target_min" defaultValue={m.targetMin} inputMode="decimal" placeholder="Aucun" /></label>
      <label>Objectif max.<input name="target_max" defaultValue={m.targetMax} inputMode="decimal" placeholder="Aucun" /></label>
      <label className="wide">Valeur par défaut<input name="default_value" defaultValue={m.defaultValue} inputMode="decimal" placeholder="Aucune" /><small className="field-hint">Doit faire partie de la liste. Si présente, elle est enregistrée quand tu laisses le choix vide sur la Journée et sert aux habitudes liées à cette échelle.</small></label>
    </>
  );
}

export function ScalesPage() {
  useTitle('Échelles');
  const { data, error, reload } = useResource<{ scales: MeasurementView[]; system: MeasurementView[]; new: MeasurementView }>('/api/scales');
  if (!data) return <PageState error={error} narrow={false} />;
  return (
    <main id="main" className="page">
      <BackLink />
      <div className="section-heading">
        <div>
          <h1>Échelles</h1>
          <p className="hint">Valeurs choisies dans une liste fixe (ex. productivité sur Fibonacci 1, 2, 3, 5, 8, 13). Pour une valeur continue, utilise plutôt <Link href="/app/measurements">Mesures</Link>.</p>
        </div>
      </div>

      <section className="settings-section">
        <h2>Nouvelle échelle</h2>
        <ApiForm action="/api/scales" className="habit-form scale-form" onDone={reload} reset aria-label="Nouvelle échelle">
          <div className="measurement-fields"><ScaleFields m={data.new} /></div>
          <div className="measurement-actions"><button type="submit" data-done="Échelle ajoutée">Ajouter</button></div>
        </ApiForm>
      </section>

      <section className="settings-section">
        <div className="order-toolbar">
          <div>
            <h2>Échelles existantes</h2>
            <p className="hint">Glisse la poignée pour changer l’ordre. Il est enregistré dès que tu lâches.</p>
          </div>
        </div>
        <SortableList items={data.scales} endpoint="/api/scales/reorder" onSaved={reload}>
          {(m, handle) => (
            <ApiForm action="/api/scales" className={`habit-form scale-form sortable-habit${m.archived ? ' archived' : ''}`} onDone={reload} aria-label={m.name}>
              {handle}
              <input type="hidden" name="id" value={m.id} />
              <div className="measurement-fields">
                <ScaleFields m={m} />
                <ArchivedField m={m} />
              </div>
              <RowActions m={m} deleteAction="/api/scales/delete" />
            </ApiForm>
          )}
        </SortableList>
        {data.scales.length === 0 && <p className="empty">Aucune échelle pour le moment.</p>}
        <p className="hint">Une échelle avec des valeurs ne peut qu’être archivée. Modifier la liste n’est permis que si toutes les valeurs déjà enregistrées restent dedans.</p>
      </section>

      {data.system.length > 0 && (
        <section className="settings-section">
          <h2>Gérées par Praxis</h2>
          <p className="hint">Échelles intégrées par Praxis. Elles ne peuvent être ni modifiées ni supprimées.</p>
          <div className="settings-list">
            {data.system.map((m) => (
              <div key={m.id} className="settings-card system-scale" aria-label="Échelle gérée par Praxis">
                <div className="system-scale-heading">
                  <strong>{m.name}</strong>
                  <small className="muted">Clé <code>{m.key}</code> · {m.valueCount} valeur(s)</small>
                </div>
                <dl className="system-scale-fields">
                  <div><dt>Valeurs</dt><dd>{m.scaleList}</dd></div>
                  {m.hint && <div><dt>Aide</dt><dd>{m.hint}</dd></div>}
                </dl>
              </div>
            ))}
          </div>
        </section>
      )}
    </main>
  );
}
