import { useState, type ReactNode } from 'react';
import { PageState } from '../chrome';
import { useResource, useTitle } from '../hooks';
import { Actions, DangerDelete, EyeOff, Field, HIDDEN_HINT, ManagedList, More, Sheet, SheetForm, SwitchField } from '../sheet';
import { CategoryPicker } from '../categories';

export type MeasurementView = {
  id: number; key: string; name: string; unit: string; hint: string; scaleList: string;
  step: string; min: string; max: string; targetMin: string; targetMax: string; defaultValue: string;
  archived: boolean; valueCount: number; steps: { value: string; label: string; selected: boolean }[] | null;
  hasCustomMin: boolean; hasCustomMax: boolean; derivedByName: string; categoryId: number | null; hidden: boolean;
};

// "7–9 h", "≤ 3", "≥ 2 km" or just the unit.
export function HiddenMeta({ m, children }: { m: MeasurementView; children: ReactNode }) {
  return <>{m.hidden && <span className="set-tag is-quiet is-hidden" title="Masquée"><EyeOff /></span>}{children}</>;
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
  if (isNew) return <Actions><button type="submit" className="primary-action wide">Ajouter</button></Actions>;
  if (m.valueCount === 0) {
    return (
      <Actions>
        <button type="submit" className="sf-danger" data-action={deleteAction} formNoValidate>Supprimer</button>
        <button type="submit" className="primary-action">Enregistrer</button>
      </Actions>
    );
  }
  if (m.archived) {
    return (
      <DangerDelete action={purgeAction} name={m.name} valueCount={m.valueCount} blockedBy={m.derivedByName || null}>
        <button type="submit" className="sf-secondary" data-field="archived" data-value="">Réactiver</button>
        <button type="submit" className="primary-action">Enregistrer</button>
      </DangerDelete>
    );
  }
  return (
    <Actions>
      <button type="submit" className="sf-secondary" data-field="archived" data-value="on">Archiver</button>
      <button type="submit" className="primary-action">Enregistrer</button>
    </Actions>
  );
}

function MeasurementForm({ m, isNew, onSaved }: { m: MeasurementView; isNew: boolean; onSaved: () => unknown }) {
  const step = (m.steps ?? []).find((s) => s.selected)?.value ?? m.step;
  return (
    <SheetForm action="/api/measurements" onSaved={onSaved} label={isNew ? 'Nouvelle mesure' : m.name}>
      {!isNew && <input type="hidden" name="id" value={m.id} />}
      {m.archived && <input type="hidden" name="archived" value="on" />}
      <div className="sf-grid">
        <Field label="Nom" wide><input name="name" defaultValue={m.name} required maxLength={80} placeholder="ex. Sommeil" /></Field>
        <Field label="Unité"><input name="unit" defaultValue={m.unit} maxLength={20} placeholder="h, km…" /></Field>
        <Field label="Objectif">
          <span className="sf-range">
            <input name="target_min" defaultValue={m.targetMin} inputMode="decimal" placeholder="min" aria-label="Objectif minimum" />
            <span aria-hidden="true">à</span>
            <input name="target_max" defaultValue={m.targetMax} inputMode="decimal" placeholder="max" aria-label="Objectif maximum" />
          </span>
        </Field>
        <CategoryPicker initial={m.categoryId} />
      </div>
      <More open={m.hasCustomMin || m.hasCustomMax || undefined}>
        <SwitchField name="hidden" label="Masquer dans la Journée" initial={m.hidden} hint={HIDDEN_HINT} />
        <Field label="Précision"><select name="step" defaultValue={step}>
          {(m.steps ?? []).map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
        </select></Field>
        <Field label="Par défaut"><input name="default_value" defaultValue={m.defaultValue} inputMode="decimal" placeholder="Aucune" /></Field>
        <Field label="Bornes de saisie" wide>
          <span className="sf-range">
            <input name="min" defaultValue={m.min} inputMode="decimal" placeholder="0" aria-label="Minimum" />
            <span aria-hidden="true">à</span>
            <input name="max" defaultValue={m.max} inputMode="decimal" placeholder="aucune" aria-label="Maximum" />
          </span>
        </Field>
        <Field label="Aide" wide><input name="hint" defaultValue={m.hint} maxLength={200} placeholder="Affichée sous la mesure" /></Field>
      </More>
      <MeasureActions m={m} deleteAction="/api/measurements/delete" purgeAction="/api/measurements/purge" isNew={isNew} />
    </SheetForm>
  );
}

export function MeasurementsPage() {
  useTitle('Mesures');
  const { data, error, reload } = useResource<{ measurements: MeasurementView[]; new: MeasurementView }>('/api/measurements');
  const [open, setOpen] = useState<{ m: MeasurementView; isNew: boolean } | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;
  const saved = async () => { setOpen(null); await reload(); };
  return (
    <>
      <ManagedList
        title="Mesures"
        addLabel="Ajouter une mesure"
        items={data.measurements.filter((m) => !m.archived)}
        archived={data.measurements.filter((m) => m.archived)}
        meta={(m) => <HiddenMeta m={m}>{goalLabel(m)}</HiddenMeta>}
        onOpen={(m) => setOpen({ m, isNew: false })}
        onAdd={() => setOpen({ m: data.new, isNew: true })}
        reorderEndpoint="/api/measurements/reorder"
        reload={reload}
      />
      <Sheet item={open} onClose={() => setOpen(null)} title={(o) => (o.isNew ? 'Nouvelle mesure' : o.m.name)} form>
        {(o) => <MeasurementForm key={o.isNew ? 'new' : o.m.id} m={o.m} isNew={o.isNew} onSaved={saved} />}
      </Sheet>
    </>
  );
}
