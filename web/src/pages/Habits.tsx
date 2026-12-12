import { useState } from 'react';
import { PageState } from '../chrome';
import { formatNumber } from '../chart';
import { useResource, useTitle } from '../hooks';
import { Actions, DangerDelete, EyeOff, Field, HIDDEN_HINT, ManagedList, More, Sheet, SheetForm, SwitchField } from '../sheet';
import { CatBadge, CategoryPicker, useCategories } from '../categories';

type Habit = {
  id: number; name: string; criterion: string; position: number; activeFrom: string; activeUntil: string;
  derivedMeasurementId: number | null; derivedOp: string; derivedThreshold: number | null;
  valueCount: number;
  categoryId: number | null; suivi: boolean; period: Period; target: number; hidden: boolean;
};
type Period = 'day' | 'week' | 'month';
const PERIODS: { value: Period; label: string; max: number }[] = [
  { value: 'day', label: 'Chaque jour', max: 1 },
  { value: 'week', label: 'Par semaine', max: 7 },
  { value: 'month', label: 'Par mois', max: 31 },
];

export function frequencyText(h: Pick<Habit, 'period' | 'target'>) {
  if (h.period === 'week') return `${h.target}×/sem.`;
  if (h.period === 'month') return `${h.target}×/mois`;
  return '';
}

// "Compte dans mes objectifs" off makes a suivi: tracked, never scored.
// On, the frequency decides how the goal is judged.
function GoalFields({ habit }: { habit: Habit }) {
  const [counts, setCounts] = useState(!habit.suivi);
  const [period, setPeriod] = useState<Period>(habit.suivi ? 'day' : habit.period || 'day');
  const [target, setTarget] = useState(habit.period === 'day' ? 3 : habit.target);
  const max = PERIODS.find((p) => p.value === period)!.max;
  const clamped = Math.min(Math.max(target, 1), max);
  return (
    <>
      <input type="hidden" name="suivi" value={counts ? '0' : '1'} />
      <input type="hidden" name="period" value={counts ? period : 'day'} />
      <input type="hidden" name="target" value={counts && period !== 'day' ? clamped : 1} />
      <div className="sf-field wide sf-switch-field">
        <span className="sf-switch-text">
          <span id="counts-label">Compte dans mes objectifs</span>
          <span className="sf-hint" id="counts-hint">
            {counts ? 'Entre dans le score et les séries.' : 'Suivi : noté, mais hors score et sans série.'}
          </span>
        </span>
        <button type="button" role="switch" className="set-switch" aria-checked={counts} aria-labelledby="counts-label" aria-describedby="counts-hint" onClick={() => setCounts(!counts)}>
          <span aria-hidden="true" />
        </button>
      </div>
      {counts && (
        <div className="sf-field wide">
          <span id="period-label">Fréquence</span>
          <div className="px-segments" role="radiogroup" aria-labelledby="period-label">
            {PERIODS.map((p) => (
              <label key={p.value}>
                <input type="radio" name="period_ui" checked={period === p.value} onChange={() => setPeriod(p.value)} />
                <span>{p.label}</span>
              </label>
            ))}
          </div>
          {period !== 'day' && (
            <div className="sf-stepper" role="group" aria-label="Nombre de fois">
              <button type="button" aria-label="Moins" onClick={() => setTarget(clamped - 1)} disabled={clamped <= 1}>−</button>
              <output aria-live="polite">{clamped} fois par {period === 'week' ? 'semaine' : 'mois'}</output>
              <button type="button" aria-label="Plus" onClick={() => setTarget(clamped + 1)} disabled={clamped >= max}>+</button>
            </div>
          )}
        </div>
      )}
    </>
  );
}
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
        <CategoryPicker initial={habit.categoryId} />
        <GoalFields habit={habit} />
      </div>
      <More open={linked !== '' || undefined}>
        <SwitchField name="hidden" label="Masquer dans la Journée" initial={habit.hidden} hint={HIDDEN_HINT} />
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

const blank: Habit = { id: 0, name: '', criterion: '', position: 0, activeFrom: '', activeUntil: '', derivedMeasurementId: null, derivedOp: '<=', derivedThreshold: 0, valueCount: 0, categoryId: null, suivi: false, period: 'day', target: 1, hidden: false };

export function HabitsPage() {
  useTitle('Habitudes');
  const { data, error, reload } = useResource<HabitsData>('/api/habits');
  const categories = useCategories();
  const [open, setOpen] = useState<{ habit: Habit; isNew: boolean } | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;
  const saved = async () => { setOpen(null); await Promise.all([reload(), categories.reload()]); };
  const categoryOf = (id: number | null) => categories.data?.categories.find((c) => c.id === id);
  const opLabel = (op: string) => data.derivedOps.find((o) => o.value === op)?.label ?? op;
  const measure = (id: number) => data.linkCandidates.find((c) => c.id === id)?.label.split(' (')[0] ?? '';
  return (
    <>
      <ManagedList
        title="Habitudes"
        addLabel="Ajouter une habitude"
        items={data.habits.filter((h) => !h.activeUntil)}
        archived={data.habits.filter((h) => h.activeUntil)}
        meta={(h) => {
          const c = categoryOf(h.categoryId);
          const freq = frequencyText(h);
          return (
            <>
              {h.hidden && <span className="set-tag is-quiet is-hidden" title="Masquée"><EyeOff /></span>}
              {c && <CatBadge c={c} small />}
              {h.suivi && <span className="set-tag is-quiet">Suivi</span>}
              {freq && <span className="set-tag">{freq}</span>}
              {h.derivedMeasurementId != null && (
                <span className="set-tag" title={`${measure(h.derivedMeasurementId)} ${opLabel(h.derivedOp)} ${formatNumber(h.derivedThreshold ?? 0)}`}>Auto</span>
              )}
            </>
          );
        }}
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
