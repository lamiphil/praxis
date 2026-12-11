import { useState } from 'react';
import { PageState } from '../chrome';
import { formatNumber } from '../chart';
import { useResource, useTitle } from '../hooks';
import { Actions, DangerDelete, Field, ManagedList, More, Sheet, SheetForm } from '../sheet';

type Habit = {
  id: number; name: string; criterion: string; position: number; activeFrom: string; activeUntil: string;
  derivedMeasurementId: number | null; derivedOp: string; derivedThreshold: number | null;
  valueCount: number;
};
type Option = { value: string; label: string };
type HabitsData = {
  habits: Habit[]; today: string; nextPosition: number;
  linkCandidates: { id: number; label: string }[]; derivedOps: Option[];
};

function HabitForm({ habit, isNew, data, onSaved }: { habit: Habit; isNew: boolean; data: HabitsData; onSaved: () => unknown }) {
  const [linked, setLinked] = useState(habit.derivedMeasurementId != null ? String(habit.derivedMeasurementId) : '');
  return (
    <SheetForm action="/api/habits" onSaved={onSaved} label={isNew ? 'Nouvelle habitude' : habit.name}>
      {isNew ? <input type="hidden" name="position" value={data.nextPosition} /> : <input type="hidden" name="id" value={habit.id} />}
      {!habit.activeUntil && <input type="hidden" name="active_until" value="" />}
      <div className="sf-grid">
        <Field label="Nom" wide><input name="name" defaultValue={habit.name} required maxLength={80} placeholder="ex. Lecture" /></Field>
        <Field label="Critère" wide><input name="criterion" defaultValue={habit.criterion} maxLength={200} placeholder="ex. 20 pages (optionnel)" /></Field>
      </div>
      <More open={linked !== '' || undefined}>
        <Field label="Active dès"><input name="active_from" type="date" defaultValue={habit.activeFrom || data.today} required /></Field>
        {habit.activeUntil && <Field label="Archivée le"><input name="active_until" type="date" defaultValue={habit.activeUntil} /></Field>}
        <Field label="Cochée selon une mesure" wide>
          <select name="derived_measurement_id" value={linked} onChange={(e) => setLinked(e.target.value)}>
            <option value="">Non, je la coche moi-même</option>
            {data.linkCandidates.map((c) => <option key={c.id} value={c.id}>{c.label}</option>)}
          </select>
        </Field>
        {linked ? (
          <>
            <Field label="Si la valeur est">
              <select name="derived_op" defaultValue={habit.derivedMeasurementId != null ? habit.derivedOp : '<='}>
                {data.derivedOps.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
              </select>
            </Field>
            <Field label="Seuil"><input name="derived_threshold" type="number" step="any" inputMode="decimal" defaultValue={habit.derivedThreshold ?? 0} /></Field>
          </>
        ) : (
          <>
            <input type="hidden" name="derived_op" value="<=" />
            <input type="hidden" name="derived_threshold" value="0" />
          </>
        )}
      </More>
      {isNew ? (
        <Actions><button type="submit" className="primary-action wide">Ajouter</button></Actions>
      ) : habit.activeUntil ? (
        <DangerDelete action="/api/habits/delete" name={habit.name} valueCount={habit.valueCount}>
          <button type="submit" className="sf-secondary" data-action="/api/habits/reactivate" formNoValidate>Réactiver</button>
          <button type="submit" className="primary-action">Enregistrer</button>
        </DangerDelete>
      ) : (
        <Actions>
          <button type="submit" className="sf-secondary" data-action="/api/habits/archive" formNoValidate>Archiver</button>
          <button type="submit" className="primary-action">Enregistrer</button>
        </Actions>
      )}
    </SheetForm>
  );
}

const blank: Habit = { id: 0, name: '', criterion: '', position: 0, activeFrom: '', activeUntil: '', derivedMeasurementId: null, derivedOp: '<=', derivedThreshold: 0, valueCount: 0 };

export function HabitsPage() {
  useTitle('Habitudes');
  const { data, error, reload } = useResource<HabitsData>('/api/habits');
  const [open, setOpen] = useState<{ habit: Habit; isNew: boolean } | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;
  const saved = async () => { setOpen(null); await reload(); };
  const opLabel = (op: string) => data.derivedOps.find((o) => o.value === op)?.label ?? op;
  const measure = (id: number) => data.linkCandidates.find((c) => c.id === id)?.label.split(' (')[0] ?? '';
  return (
    <>
      <ManagedList
        title="Habitudes"
        addLabel="Ajouter une habitude"
        items={data.habits.filter((h) => !h.activeUntil)}
        archived={data.habits.filter((h) => h.activeUntil)}
        meta={(h) => (h.derivedMeasurementId != null
          ? <span className="set-tag" title={`${measure(h.derivedMeasurementId)} ${opLabel(h.derivedOp)} ${formatNumber(h.derivedThreshold ?? 0)}`}>Auto</span>
          : null)}
        onOpen={(habit) => setOpen({ habit, isNew: false })}
        onAdd={() => setOpen({ habit: blank, isNew: true })}
        reorderEndpoint="/api/habits/reorder"
        reload={reload}
      />
      <Sheet item={open} onClose={() => setOpen(null)} title={(o) => (o.isNew ? 'Nouvelle habitude' : o.habit.name)} form>
        {(o) => <HabitForm key={o.isNew ? 'new' : o.habit.id} habit={o.habit} isNew={o.isNew} data={data} onSaved={saved} />}
      </Sheet>
    </>
  );
}
