import { useState, type ReactNode } from 'react';
import { type ScaleDirection } from '../api';
import { PageState } from '../chrome';
import { useResource, useTitle } from '../hooks';
import { Actions, DangerDelete, EyeOff, Field, HIDDEN_HINT, ManagedList, More, Sheet, SheetForm, SwitchField } from '../sheet';
import { CategoryPicker } from '../categories';
import { text, useLanguage } from '../i18n';

export type MeasurementView = {
  id: number; key: string; name: string; unit: string; hint: string; scaleList: string; scaleDirection: ScaleDirection;
  step: string; min: string; max: string; targetMin: string; targetMax: string; defaultValue: string;
  archived: boolean; valueCount: number; steps: { value: string; label: string; selected: boolean }[] | null;
  hasCustomMin: boolean; hasCustomMax: boolean; derivedByName: string; categoryId: number | null; hidden: boolean;
};

// "7–9 h", "≤ 3", "≥ 2 km" or just the unit.
export function HiddenMeta({ m, children }: { m: MeasurementView; children: ReactNode }) {
  const { language } = useLanguage();
  return <>{m.hidden && <span className="set-tag is-quiet is-hidden" title={text(language, 'Masquée', 'Hidden')}><EyeOff /></span>}{children}</>;
}

export function goalLabel(m: MeasurementView) {
  const unit = m.unit ? ` ${m.unit}` : '';
  if (m.targetMin && m.targetMax) return m.targetMin === m.targetMax ? `${m.targetMin}${unit}` : `${m.targetMin}–${m.targetMax}${unit}`;
  if (m.targetMin) return `≥ ${m.targetMin}${unit}`;
  if (m.targetMax) return `≤ ${m.targetMax}${unit}`;
  return m.unit;
}

// Footer shared by Mesures and Échelles.
//   - new row         → Ajouter
//   - no value yet    → Supprimer (the existing empty-delete) + Enregistrer
//   - archived + data → Réactiver + Enregistrer + two-step Supprimer définitivement
//   - active + data   → Archiver + Enregistrer
export function MeasureActions({ m, deleteAction, purgeAction, isNew }: {
  m: MeasurementView; deleteAction: string; purgeAction: string; isNew: boolean;
}) {
  const { language } = useLanguage();
  if (isNew) return <Actions><button type="submit" className="primary-action wide">{text(language, 'Ajouter', 'Add')}</button></Actions>;
  if (m.valueCount === 0) {
    return (
      <Actions>
        <button type="submit" className="sf-danger" data-action={deleteAction} formNoValidate>{text(language, 'Supprimer', 'Delete')}</button>
        <button type="submit" className="primary-action">{text(language, 'Enregistrer', 'Save')}</button>
      </Actions>
    );
  }
  if (m.archived) {
    return (
      <DangerDelete action={purgeAction} name={m.name} valueCount={m.valueCount} blockedBy={m.derivedByName || null}>
        <button type="submit" className="sf-secondary" data-field="archived" data-value="">{text(language, 'Réactiver', 'Reactivate')}</button>
        <button type="submit" className="primary-action">{text(language, 'Enregistrer', 'Save')}</button>
      </DangerDelete>
    );
  }
  return (
    <Actions>
      <button type="submit" className="sf-secondary" data-field="archived" data-value="on">{text(language, 'Archiver', 'Archive')}</button>
      <button type="submit" className="primary-action">{text(language, 'Enregistrer', 'Save')}</button>
    </Actions>
  );
}

export function MeasurementForm({ m, isNew, onSaved }: { m: MeasurementView; isNew: boolean; onSaved: () => unknown }) {
  const { language } = useLanguage();
  const step = (m.steps ?? []).find((s) => s.selected)?.value ?? m.step;
  return (
    <SheetForm action="/api/measurements" onSaved={onSaved} label={isNew ? text(language, 'Nouvelle mesure', 'New measurement') : m.name}>
      {!isNew && <input type="hidden" name="id" value={m.id} />}
      {m.archived && <input type="hidden" name="archived" value="on" />}
      <div className="sf-grid">
        <Field label={text(language, 'Nom', 'Name')} wide><input name="name" defaultValue={m.name} required maxLength={80} placeholder="ex. Sommeil" /></Field>
        <Field label={text(language, 'Unité', 'Unit')}><input name="unit" defaultValue={m.unit} maxLength={20} placeholder="h, km…" /></Field>
        <Field label={text(language, 'Objectif', 'Goal')}>
          <span className="sf-range">
            <input name="target_min" defaultValue={m.targetMin} inputMode="decimal" placeholder="min" aria-label={text(language, 'Objectif minimum', 'Minimum goal')} />
            <span aria-hidden="true">{text(language, 'à', 'to')}</span>
            <input name="target_max" defaultValue={m.targetMax} inputMode="decimal" placeholder="max" aria-label={text(language, 'Objectif maximum', 'Maximum goal')} />
          </span>
        </Field>
        <CategoryPicker initial={m.categoryId} />
      </div>
      <More open={m.hasCustomMin || m.hasCustomMax || undefined}>
        <SwitchField name="hidden" label={text(language, 'Masquer dans la Journée', 'Hide on Day')} initial={m.hidden} hint={HIDDEN_HINT} />
        <Field label={text(language, 'Précision', 'Precision')}><select name="step" defaultValue={step}>
          {(m.steps ?? []).map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
        </select></Field>
        <Field label={text(language, 'Par défaut', 'Default')}><input name="default_value" defaultValue={m.defaultValue} inputMode="decimal" placeholder={text(language, 'Aucune', 'None')} /></Field>
        <Field label={text(language, 'Bornes de saisie', 'Input limits')} wide>
          <span className="sf-range">
            <input name="min" defaultValue={m.min} inputMode="decimal" placeholder="0" aria-label={text(language, 'Minimum', 'Minimum')} />
            <span aria-hidden="true">{text(language, 'à', 'to')}</span>
            <input name="max" defaultValue={m.max} inputMode="decimal" placeholder={text(language, 'aucune', 'none')} aria-label={text(language, 'Maximum', 'Maximum')} />
          </span>
        </Field>
        <Field label={text(language, 'Aide', 'Help')} wide><input name="hint" defaultValue={m.hint} maxLength={200} placeholder={text(language, 'Affichée sous la mesure', 'Shown below the measurement')} /></Field>
      </More>
      <MeasureActions m={m} deleteAction="/api/measurements/delete" purgeAction="/api/measurements/purge" isNew={isNew} />
    </SheetForm>
  );
}

export type MeasurementsData = { measurements: MeasurementView[]; new: MeasurementView };

export function MeasurementsPage() {
  const { language } = useLanguage();
  useTitle(text(language, 'Mesures', 'Measurements'));
  const { data, error, reload } = useResource<MeasurementsData>('/api/measurements');
  const [open, setOpen] = useState<{ m: MeasurementView; isNew: boolean } | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;
  const saved = async () => { setOpen(null); await reload(); };
  return (
    <>
      <ManagedList
        title={text(language, 'Mesures', 'Measurements')}
        addLabel={text(language, 'Ajouter une mesure', 'Add measurement')}
        items={data.measurements.filter((m) => !m.archived)}
        archived={data.measurements.filter((m) => m.archived)}
        meta={(m) => <HiddenMeta m={m}>{goalLabel(m)}</HiddenMeta>}
        onOpen={(m) => setOpen({ m, isNew: false })}
        onAdd={() => setOpen({ m: data.new, isNew: true })}
        reorderEndpoint="/api/measurements/reorder"
        reload={reload}
      />
      <Sheet item={open} onClose={() => setOpen(null)} title={(o) => (o.isNew ? text(language, 'Nouvelle mesure', 'New measurement') : o.m.name)} form>
        {(o) => <MeasurementForm key={o.isNew ? 'new' : o.m.id} m={o.m} isNew={o.isNew} onSaved={saved} />}
      </Sheet>
    </>
  );
}
