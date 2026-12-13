import { useState } from 'react';
import { PageState } from '../chrome';
import { formatNumber } from '../chart';
import { useResource, useTitle } from '../hooks';
import { Actions, DangerDelete, EyeOff, Field, HIDDEN_HINT, ManagedList, More, Sheet, SheetForm, SwitchField } from '../sheet';
import { CatBadge, CategoryPicker, useCategories } from '../categories';
import { text, useLanguage } from '../i18n';

export type Habit = {
  id: number; name: string; criterion: string; position: number; activeFrom: string; activeUntil: string;
  derivedMeasurementId: number | null; derivedOp: string; derivedThreshold: number | null;
  valueCount: number;
  categoryId: number | null; suivi: boolean; period: Period; target: number; hidden: boolean;
};
type Period = 'day' | 'week' | 'month';
const PERIODS: { value: Period; max: number }[] = [
  { value: 'day', max: 1 }, { value: 'week', max: 7 }, { value: 'month', max: 31 },
];

export function frequencyText(h: Pick<Habit, 'period' | 'target'>) {
  if (h.period === 'week') return `${h.target}×/${document.documentElement.lang === 'en' ? 'wk' : 'sem.'}`;
  if (h.period === 'month') return `${h.target}×/${document.documentElement.lang === 'en' ? 'mo' : 'mois'}`;
  return '';
}

// "Compte dans mes objectifs" off makes a suivi: tracked, never scored.
// On, the frequency decides how the goal is judged.
function GoalFields({ habit }: { habit: Habit }) {
  const { language } = useLanguage();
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
          <span id="counts-label">{text(language, 'Compte dans mes objectifs', 'Counts toward my goals')}</span>
          <span className="sf-hint" id="counts-hint">
            {counts ? text(language, 'Entre dans le score et les séries.', 'Included in score and streaks.') : text(language, 'Suivi : noté, mais hors score et sans série.', 'Tracked, but not scored and without streaks.')}
          </span>
        </span>
        <button type="button" role="switch" className="set-switch" aria-checked={counts} aria-labelledby="counts-label" aria-describedby="counts-hint" onClick={() => setCounts(!counts)}>
          <span aria-hidden="true" />
        </button>
      </div>
      {counts && (
        <div className="sf-field wide">
          <span id="period-label">{text(language, 'Fréquence', 'Frequency')}</span>
          <div className="px-segments" role="radiogroup" aria-labelledby="period-label">
            {PERIODS.map((p) => (
              <label key={p.value}>
                <input type="radio" name="period_ui" checked={period === p.value} onChange={() => setPeriod(p.value)} />
                <span>{p.value === 'day' ? text(language, 'Chaque jour', 'Every day') : p.value === 'week' ? text(language, 'Par semaine', 'Per week') : text(language, 'Par mois', 'Per month')}</span>
              </label>
            ))}
          </div>
          {period !== 'day' && (
            <div className="sf-stepper" role="group" aria-label={text(language, 'Nombre de fois', 'Number of times')}>
              <button type="button" aria-label={text(language, 'Moins', 'Less')} onClick={() => setTarget(clamped - 1)} disabled={clamped <= 1}>−</button>
              <output aria-live="polite">{clamped} {text(language, 'fois par', 'times per')} {period === 'week' ? text(language, 'semaine', 'week') : text(language, 'mois', 'month')}</output>
              <button type="button" aria-label={text(language, 'Plus', 'More')} onClick={() => setTarget(clamped + 1)} disabled={clamped >= max}>+</button>
            </div>
          )}
        </div>
      )}
    </>
  );
}
type Option = { value: string; label: string };
export type HabitsData = {
  habits: Habit[]; today: string; nextPosition: number;
  linkCandidates: { id: number; label: string }[]; derivedOps: Option[];
};

export function HabitForm({ habit, isNew, data, onSaved }: { habit: Habit; isNew: boolean; data: HabitsData; onSaved: () => unknown }) {
  const { language } = useLanguage();
  const [linked, setLinked] = useState(habit.derivedMeasurementId != null ? String(habit.derivedMeasurementId) : '');
  return (
    <SheetForm action="/api/habits" onSaved={onSaved} label={isNew ? text(language, 'Nouvelle habitude', 'New habit') : habit.name}>
      {isNew ? <input type="hidden" name="position" value={data.nextPosition} /> : <input type="hidden" name="id" value={habit.id} />}
      {!habit.activeUntil && <input type="hidden" name="active_until" value="" />}
      <div className="sf-grid">
        <Field label={text(language, 'Nom', 'Name')} wide><input name="name" defaultValue={habit.name} required maxLength={80} placeholder="ex. Lecture" /></Field>
        <Field label={text(language, 'Critère', 'Criterion')} wide><input name="criterion" defaultValue={habit.criterion} maxLength={200} placeholder="ex. 20 pages (optionnel)" /></Field>
        <CategoryPicker initial={habit.categoryId} />
        <GoalFields habit={habit} />
      </div>
      <More open={linked !== '' || undefined}>
        <SwitchField name="hidden" label={text(language, 'Masquer dans la Journée', 'Hide on Day')} initial={habit.hidden} hint={HIDDEN_HINT} />
        <Field label={text(language, 'Active dès', 'Active from')}><input name="active_from" type="date" defaultValue={habit.activeFrom || data.today} required /></Field>
        {habit.activeUntil && <Field label={text(language, 'Archivée le', 'Archived on')}><input name="active_until" type="date" defaultValue={habit.activeUntil} /></Field>}
        <Field label={text(language, 'Cochée selon une mesure', 'Checked from a measurement')} wide>
          <select name="derived_measurement_id" value={linked} onChange={(e) => setLinked(e.target.value)}>
            <option value="">{text(language, 'Non, je la coche moi-même', 'No, I check it myself')}</option>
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
        <Actions><button type="submit" className="primary-action wide">{text(language, 'Ajouter', 'Add')}</button></Actions>
      ) : habit.activeUntil ? (
        <DangerDelete action="/api/habits/delete" name={habit.name} valueCount={habit.valueCount}>
          <button type="submit" className="sf-secondary" data-action="/api/habits/reactivate" formNoValidate>{text(language, 'Réactiver', 'Reactivate')}</button>
          <button type="submit" className="primary-action">{text(language, 'Enregistrer', 'Save')}</button>
        </DangerDelete>
      ) : (
        <Actions>
          <button type="submit" className="sf-secondary" data-action="/api/habits/archive" formNoValidate>{text(language, 'Archiver', 'Archive')}</button>
          <button type="submit" className="primary-action">{text(language, 'Enregistrer', 'Save')}</button>
        </Actions>
      )}
    </SheetForm>
  );
}

export const blankHabit: Habit = { id: 0, name: '', criterion: '', position: 0, activeFrom: '', activeUntil: '', derivedMeasurementId: null, derivedOp: '<=', derivedThreshold: 0, valueCount: 0, categoryId: null, suivi: false, period: 'day', target: 1, hidden: false };

export function HabitsPage() {
  const { language } = useLanguage();
  useTitle(text(language, 'Habitudes', 'Habits'));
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
        title={text(language, 'Habitudes', 'Habits')}
        addLabel={text(language, 'Ajouter une habitude', 'Add habit')}
        items={data.habits.filter((h) => !h.activeUntil)}
        archived={data.habits.filter((h) => h.activeUntil)}
        meta={(h) => {
          const c = categoryOf(h.categoryId);
          const freq = frequencyText(h);
          return (
            <>
              {h.hidden && <span className="set-tag is-quiet is-hidden" title={text(language, 'Masquée', 'Hidden')}><EyeOff /></span>}
              {c && <CatBadge c={c} small />}
              {h.suivi && <span className="set-tag is-quiet">{text(language, 'Suivi', 'Tracking')}</span>}
              {freq && <span className="set-tag">{freq}</span>}
              {h.derivedMeasurementId != null && (
                <span className="set-tag" title={`${measure(h.derivedMeasurementId)} ${opLabel(h.derivedOp)} ${formatNumber(h.derivedThreshold ?? 0)}`}>{text(language, 'Auto', 'Auto')}</span>
              )}
            </>
          );
        }}
        onOpen={(habit) => setOpen({ habit, isNew: false })}
        onAdd={() => setOpen({ habit: blankHabit, isNew: true })}
        reorderEndpoint="/api/habits/reorder"
        reload={reload}
      />
      <Sheet item={open} onClose={() => setOpen(null)} title={(o) => (o.isNew ? text(language, 'Nouvelle habitude', 'New habit') : o.habit.name)} form>
        {(o) => <HabitForm key={o.isNew ? 'new' : o.habit.id} habit={o.habit} isNew={o.isNew} data={data} onSaved={saved} />}
      </Sheet>
    </>
  );
}
