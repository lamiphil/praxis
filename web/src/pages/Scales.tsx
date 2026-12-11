import { useState } from 'react';
import { PageState } from '../chrome';
import { useResource, useTitle } from '../hooks';
import { Field, ManagedList, More, Sheet, SheetForm } from '../sheet';
import { MeasureActions, type MeasurementView } from './Measurements';

const PRESETS = [
  { label: 'Fibonacci', values: '1, 2, 3, 5, 8, 13' },
  { label: '1 à 5', values: '1, 2, 3, 4, 5' },
  { label: '1 à 10', values: '1, 2, 3, 4, 5, 6, 7, 8, 9, 10' },
];

const parse = (list: string) => list.split(',').map((v) => v.trim()).filter(Boolean);
const normalize = (list: string) => parse(list).join(', ');

// "Fibonacci", "1 à 5" or the values themselves.
const valuesLabel = (m: MeasurementView) =>
  PRESETS.find((p) => p.values === normalize(m.scaleList))?.label ?? parse(m.scaleList).join(' · ');

function ScaleForm({ m, isNew, onSaved }: { m: MeasurementView; isNew: boolean; onSaved: () => unknown }) {
  const initial = isNew ? PRESETS[0].values : normalize(m.scaleList);
  const [values, setValues] = useState(initial);
  const [custom, setCustom] = useState(!PRESETS.some((p) => p.values === initial));
  const list = parse(values);
  const choice = (name: string, current: string, empty: string) => (
    <select name={name} defaultValue={current}>
      <option value="">{empty}</option>
      {list.map((v) => <option key={v} value={v}>{v}</option>)}
    </select>
  );
  return (
    <SheetForm action="/api/scales" onSaved={onSaved} label={isNew ? 'Nouvelle échelle' : m.name}>
      {!isNew && <input type="hidden" name="id" value={m.id} />}
      {m.archived && <input type="hidden" name="archived" value="on" />}
      <input type="hidden" name="scale_values" value={values} />
      <div className="sf-grid">
        <Field label="Nom" wide><input name="name" defaultValue={m.name} required maxLength={80} placeholder="ex. Productivité" /></Field>
      </div>
      <fieldset className="sf-field wide sf-values">
        <legend>Valeurs</legend>
        <div className="sf-chips">
          {PRESETS.map((p) => (
            <button key={p.label} type="button" aria-pressed={!custom && values === p.values} onClick={() => { setCustom(false); setValues(p.values); }}>{p.label}</button>
          ))}
          <button type="button" aria-pressed={custom} onClick={() => setCustom(true)}>Personnalisée</button>
        </div>
        {custom && (
          <input value={values} onChange={(e) => setValues(e.target.value)} inputMode="decimal" placeholder="ex. 1, 2, 3" aria-label="Valeurs séparées par des virgules" maxLength={200} />
        )}
        <div className="sf-preview" aria-label="Aperçu">
          {list.length > 0 ? list.map((v, i) => <span key={`${v}-${i}`}>{v}</span>) : <em>Sépare les valeurs par des virgules</em>}
        </div>
      </fieldset>
      <More>
        <Field label="Objectif min.">{choice('target_min', m.targetMin, 'Aucun')}</Field>
        <Field label="Objectif max.">{choice('target_max', m.targetMax, 'Aucun')}</Field>
        <Field label="Par défaut" wide>{choice('default_value', m.defaultValue, 'Aucune')}</Field>
        <Field label="Aide" wide><input name="hint" defaultValue={m.hint} maxLength={200} placeholder="ex. 1 = mauvais, 13 = excellent" /></Field>
      </More>
      <MeasureActions m={m} deleteAction="/api/scales/delete" isNew={isNew} />
    </SheetForm>
  );
}

export function ScalesPage() {
  useTitle('Échelles');
  const { data, error, reload } = useResource<{ scales: MeasurementView[]; system: MeasurementView[]; new: MeasurementView }>('/api/scales');
  const [open, setOpen] = useState<{ m: MeasurementView; isNew: boolean } | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;
  const saved = async () => { setOpen(null); await reload(); };
  return (
    <>
      <ManagedList
        title="Échelles"
        addLabel="Ajouter une échelle"
        items={data.scales.filter((m) => !m.archived)}
        archived={data.scales.filter((m) => m.archived)}
        meta={valuesLabel}
        onOpen={(m) => setOpen({ m, isNew: false })}
        onAdd={() => setOpen({ m: data.new, isNew: true })}
        reorderEndpoint="/api/scales/reorder"
        reload={reload}
        footer={data.system.length > 0 && (
          <div className="px-list set-system">
            {data.system.map((m) => (
              <div key={m.id} className="set-row" title="Gérée par Praxis">
                <span className="set-row-name">{m.name}</span>
                <span className="set-row-meta">{valuesLabel(m)}</span>
                <span className="set-tag">Intégrée</span>
              </div>
            ))}
          </div>
        )}
      />
      <Sheet item={open} onClose={() => setOpen(null)} title={(o) => (o.isNew ? 'Nouvelle échelle' : o.m.name)} form>
        {(o) => <ScaleForm key={o.isNew ? 'new' : o.m.id} m={o.m} isNew={o.isNew} onSaved={saved} />}
      </Sheet>
    </>
  );
}
