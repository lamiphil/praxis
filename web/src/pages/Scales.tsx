import { useState } from 'react';
import { type ScaleDirection } from '../api';
import { PageState } from '../chrome';
import { useResource, useTitle } from '../hooks';
import { Field, HIDDEN_HINT, ManagedList, More, Sheet, SheetForm, SwitchField } from '../sheet';
import { HiddenMeta } from './Measurements';
import { MeasureActions, type MeasurementView } from './Measurements';
import { CategoryPicker } from '../categories';
import { text, useLanguage } from '../i18n';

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

export function ScaleForm({ m, isNew, onSaved }: { m: MeasurementView; isNew: boolean; onSaved: () => unknown }) {
  const { language } = useLanguage();
  const initial = isNew ? PRESETS[0].values : normalize(m.scaleList);
  const [values, setValues] = useState(initial);
  const [custom, setCustom] = useState(!PRESETS.some((p) => p.values === initial));
  const [direction, setDirection] = useState<ScaleDirection>(isNew ? 'neutral' : m.scaleDirection);
  const list = parse(values);
  const choice = (name: string, current: string, empty: string) => (
    <select name={name} defaultValue={current}>
      <option value="">{empty}</option>
      {list.map((v) => <option key={v} value={v}>{v}</option>)}
    </select>
  );
  return (
    <SheetForm action="/api/scales" onSaved={onSaved} label={isNew ? text(language, 'Nouvelle échelle', 'New scale') : m.name}>
      {!isNew && <input type="hidden" name="id" value={m.id} />}
      {m.archived && <input type="hidden" name="archived" value="on" />}
      <input type="hidden" name="scale_values" value={values} />
      <input type="hidden" name="scale_direction" value={direction} />
      <div className="sf-grid">
        <Field label={text(language, 'Nom', 'Name')} wide><input name="name" defaultValue={m.name} required maxLength={80} placeholder="ex. Productivité" /></Field>
        <CategoryPicker initial={m.categoryId} />
      </div>
      <fieldset className="sf-field wide sf-values">
        <legend>{text(language, 'Valeurs', 'Values')}</legend>
        <div className="sf-chips">
          {PRESETS.map((p) => (
            <button key={p.label} type="button" aria-pressed={!custom && values === p.values} onClick={() => { setCustom(false); setValues(p.values); }}>{p.label}</button>
          ))}
          <button type="button" aria-pressed={custom} onClick={() => setCustom(true)}>{text(language, 'Personnalisée', 'Custom')}</button>
        </div>
        {custom && (
          <input value={values} onChange={(e) => setValues(e.target.value)} inputMode="decimal" placeholder="ex. 1, 2, 3" aria-label={text(language, 'Valeurs séparées par des virgules', 'Comma-separated values')} maxLength={200} />
        )}
        <div className="sf-preview" aria-label={text(language, 'Aperçu', 'Preview')}>
          {list.length > 0 ? list.map((v, i) => <span key={`${v}-${i}`}>{v}</span>) : <em>{text(language, 'Sépare les valeurs par des virgules', 'Separate values with commas')}</em>}
        </div>
      </fieldset>
      <fieldset className="sf-field wide sf-direction">
        <legend>{text(language, 'Interprétation', 'Interpretation')}</legend>
        <div className="sf-direction-segments" role="radiogroup">
          {([
            ['higher', '↑', text(language, 'Hautes', 'Higher')],
            ['lower', '↓', text(language, 'Basses', 'Lower')],
            ['neutral', '—', text(language, 'Neutre', 'Neutral')],
          ] as [ScaleDirection, string, string][]).map(([value, icon, label]) => (
            <button key={value} type="button" role="radio" aria-checked={direction === value} onClick={() => setDirection(value)}>
              <span aria-hidden="true">{icon}</span>{label}
            </button>
          ))}
        </div>
        <p className="sf-direction-help">
          {direction === 'higher'
            ? text(language, 'Les valeurs hautes sont positives.', 'Higher values are positive.')
            : direction === 'lower'
              ? text(language, 'Les valeurs basses sont positives.', 'Lower values are positive.')
              : text(language, 'Aucun sens positif ou négatif.', 'No positive or negative direction.')}
        </p>
      </fieldset>
      <More>
        <SwitchField name="hidden" label={text(language, 'Masquer dans la Journée', 'Hide on Day')} initial={m.hidden} hint={HIDDEN_HINT} />
        <Field label={text(language, 'Objectif min.', 'Minimum goal')}>{choice('target_min', m.targetMin, text(language, 'Aucun', 'None'))}</Field>
        <Field label={text(language, 'Objectif max.', 'Maximum goal')}>{choice('target_max', m.targetMax, text(language, 'Aucun', 'None'))}</Field>
        <Field label={text(language, 'Par défaut', 'Default')} wide>{choice('default_value', m.defaultValue, text(language, 'Aucune', 'None'))}</Field>
      </More>
      <MeasureActions m={m} deleteAction="/api/scales/delete" purgeAction="/api/scales/purge" isNew={isNew} />
    </SheetForm>
  );
}

export type ScalesData = { scales: MeasurementView[]; new: MeasurementView };

export function ScalesPage() {
  const { language } = useLanguage();
  useTitle(text(language, 'Échelles', 'Scales'));
  const { data, error, reload } = useResource<ScalesData>('/api/scales');
  const [open, setOpen] = useState<{ m: MeasurementView; isNew: boolean } | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;
  const saved = async () => { setOpen(null); await reload(); };
  return (
    <>
      <ManagedList
        title={text(language, 'Échelles', 'Scales')}
        addLabel={text(language, 'Ajouter une échelle', 'Add scale')}
        items={data.scales.filter((m) => !m.archived)}
        archived={data.scales.filter((m) => m.archived)}
        meta={(m) => <HiddenMeta m={m}>{valuesLabel(m)}</HiddenMeta>}
        onOpen={(m) => setOpen({ m, isNew: false })}
        onAdd={() => setOpen({ m: data.new, isNew: true })}
        reorderEndpoint="/api/scales/reorder"
        reload={reload}
      />
      <Sheet item={open} onClose={() => setOpen(null)} title={(o) => (o.isNew ? text(language, 'Nouvelle échelle', 'New scale') : o.m.name)} form>
        {(o) => <ScaleForm key={o.isNew ? 'new' : o.m.id} m={o.m} isNew={o.isNew} onSaved={saved} />}
      </Sheet>
    </>
  );
}
