import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { AnimatePresence, motion, useReducedMotion, type PanInfo } from 'motion/react';
import { Drawer } from '@base-ui/react/drawer';
import { type Category, type Day, type Draft, type Habit, type Measurement, draftFrom, fetchDay, getJSON, saveDraft } from '../api';
import { CatBadge, UNCATEGORIZED, groupByCategory, type Group } from '../categories';
import { Chevron } from '../chrome';
import { EyeSwap } from '../sheet';
import { navigate, useLocation } from '../router';
import { Sheet } from '../sheet';
import { ValueEntry } from '../entry';
import { useArrowKeys, useFinePointer } from '../hooks';
import { EASE_OUT, Minus, Pencil, Plus, Segments } from '../ui';
import { stateOf, stepValue } from '../measure';
import { text, useLanguage } from '../i18n';
import { HabitForm, blankHabit, type Habit as HabitView, type HabitsData } from './Habits';
import { MeasurementForm, type MeasurementsData, type MeasurementView } from './Measurements';
import { ScaleForm, type ScalesData } from './Scales';

type SaveState = 'saved' | 'empty' | 'dirty' | 'saving' | 'error';
type DefinitionSheet =
  | { kind: 'habit'; habit: HabitView; isNew: boolean; data: HabitsData }
  | { kind: 'measurement'; m: MeasurementView; isNew: boolean }
  | { kind: 'scale'; m: MeasurementView; isNew: boolean };


export function DayPage() {
  const { language } = useLanguage();
  const [day, setDay] = useState<Day | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [direction, setDirection] = useState(0);
  const [save, setSave] = useState<SaveState>('empty');
  const [sheet, setSheet] = useState<Measurement | null>(null);
  const [definition, setDefinition] = useState<DefinitionSheet | null>(null);
  const [definitionLoading, setDefinitionLoading] = useState(false);
  const [definitionError, setDefinitionError] = useState('');
  const [error, setError] = useState('');
  const reduce = useReducedMotion();

  const timer = useRef<number | null>(null);
  const latest = useRef<Draft | null>(null);
  const inFlight = useRef<Promise<void> | null>(null);

  const loaded = useRef<string>('');
  const request = useRef(0);
  const load = useCallback(async (date: string) => {
    const id = ++request.current;
    try {
      const next = await fetchDay(date);
      if (id !== request.current) return false; // a newer navigation won
      setDirection(loaded.current === '' || next.date === loaded.current ? 0 : next.date > loaded.current ? 1 : -1);
      loaded.current = next.date;
      setDay(next);
      const d = draftFrom(next);
      latest.current = d;
      setDraft(d);
      setSave(next.saved ? 'saved' : 'empty');
      setError('');
      document.title = `${text(language, 'Journée', 'Day')} · Praxis`;
      return true;
    } catch (e) {
      if (id === request.current) setError(e instanceof Error ? e.message : String(e));
      return false;
    }
  }, [language]);

  const runSave = useCallback(async () => {
    timer.current = null;
    const d = latest.current;
    if (!d) return true;
    if (inFlight.current) await inFlight.current.catch(() => {});
    setSave('saving');
    inFlight.current = saveDraft(d);
    try {
      await inFlight.current;
      if (latest.current === d) setSave('saved');
      setDay((prev) => prev && prev.date === d.date
        ? { ...prev, saved: true, week: prev.week.map((w) => (w.date === d.date ? { ...w, saved: true } : w)) }
        : prev);
      return true;
    } catch {
      setSave('error');
      return false;
    } finally {
      inFlight.current = null;
    }
  }, []);

  const flush = useCallback(async () => {
    if (timer.current !== null) {
      clearTimeout(timer.current);
      return runSave();
    }
    if (inFlight.current) return inFlight.current.then(() => true, () => false);
    return true;
  }, [runSave]);

  useEffect(() => {
    const onHide = () => {
      if (timer.current !== null && latest.current) saveDraft(latest.current, true).catch(() => {});
    };
    addEventListener('pagehide', onHide);
    return () => removeEventListener('pagehide', onHide);
  }, []);

  const update = useCallback((change: (d: Draft) => Draft) => {
    setDraft((prev) => {
      if (!prev) return prev;
      const next = change(prev);
      latest.current = next;
      return next;
    });
    setSave('dirty');
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = window.setTimeout(runSave, 600);
  }, [runSave]);

  const openDefinition = useCallback(async (kind: DefinitionSheet['kind'], id?: number) => {
    if (definitionLoading) return;
    setDefinitionLoading(true);
    setDefinitionError('');
    try {
      if (!await flush()) {
        setDefinitionError(text(language, 'La journée n’a pas pu être enregistrée.', 'The Day could not be saved.'));
        return;
      }
      if (kind === 'habit') {
        const data = await getJSON<HabitsData>('/api/habits');
        const habit = id === undefined ? blankHabit : data.habits.find((item) => item.id === id);
        if (!habit) throw new Error('missing habit');
        setDefinition({ kind, habit, isNew: id === undefined, data });
      } else if (kind === 'measurement') {
        const data = await getJSON<MeasurementsData>('/api/measurements');
        const m = id === undefined ? data.new : data.measurements.find((item) => item.id === id);
        if (!m) throw new Error('missing measurement');
        setDefinition({ kind, m, isNew: id === undefined });
      } else {
        const data = await getJSON<ScalesData>('/api/scales');
        const m = id === undefined ? data.new : data.scales.find((item) => item.id === id);
        if (!m) throw new Error('missing scale');
        setDefinition({ kind, m, isNew: id === undefined });
      }
    } catch {
      setDefinitionError(text(language, 'Impossible d’ouvrir les réglages.', 'Could not open settings.'));
    } finally {
      setDefinitionLoading(false);
    }
  }, [definitionLoading, flush, language]);

  // The URL owns the date: links, the week strip, swipes and Back all land here.
  const href = useLocation();
  const urlDate = new URLSearchParams(href.split('?')[1] ?? '').get('date') ?? '';
  useEffect(() => {
    (async () => {
      await flush();
      await load(urlDate);
    })();
  }, [urlDate, flush, load]);

  const go = useCallback((date: string) => {
    if (definitionLoading || !day || !date || date === day.date || date > day.today) return;
    navigate(`/day?date=${date}`);
  }, [day, definitionLoading]);

  const definitionSaved = useCallback(async () => {
    setDefinition(null);
    setDefinitionError('');
    if (day && !await load(day.date)) {
      setDefinitionError(text(language, 'Modification enregistrée, mais la journée n’a pas pu être rechargée.', 'Changes saved, but the Day could not reload.'));
    }
  }, [day, language, load]);

  const fine = useFinePointer();
  useArrowKeys(
    () => { if (day) go(day.previous); },
    () => { if (day?.canGoNext) go(day.next); },
    day !== null && sheet === null && definition === null,
  );

  const onDragEnd = (_: unknown, info: PanInfo) => {
    if (!day) return;
    const { offset, velocity } = info;
    if (Math.abs(offset.x) < 60 && Math.abs(velocity.x) < 400) return;
    if (offset.x < 0 && day.canGoNext) go(day.next);
    if (offset.x > 0) go(day.previous);
  };

  if (error && !day) return <main id="main" className="px-page"><p className="px-empty" role="alert">{error}</p></main>;
  if (!day || !draft) return <main className="px-page" aria-busy="true" />;

  const goals = day.habits.filter((h) => !h.suivi);
  const suivis = day.habits.filter((h) => h.suivi);
  // The day's score only counts daily goals: a weekly or monthly goal is
  // judged on its whole period, a suivi never.
  const daily = goals.filter((h) => h.period === 'day');
  const measures = day.measurements.filter((m) => !m.isScale);
  const scales = day.measurements.filter((m) => m.isScale);
  const has = (m: Measurement) => (draft.values.get(m.id) ?? '') !== '';
  const doneCount = daily.filter((h) => draft.done.has(h.id)).length;
  const filled = measures.filter(has).length;
  const felt = scales.filter(has).length;
  const slide = reduce ? 0 : 28;
  const categoryOf = (id: number | null) => day.categories.find((c) => c.id === id) ?? null;
  const toggle = (h: Habit) => update((d) => {
    const done = new Set(d.done);
    if (done.has(h.id)) done.delete(h.id); else done.add(h.id);
    return { ...d, done };
  });
  const row = (h: Habit, badge?: Category | null) => (
    <HabitRow
      key={h.id}
      h={h}
      checked={draft.done.has(h.id)}
      onToggle={() => toggle(h)}
      onEdit={() => openDefinition('habit', h.id)}
      editing={definitionLoading}
      badge={badge}
      reduce={!!reduce}
    />
  );
  // Hidden is visual only: counts above include hidden items.
  const shown = <T extends { hidden: boolean }>(items: T[]) => items.filter((i) => !i.hidden);
  const tucked = <T extends { hidden: boolean }>(items: T[]) => items.filter((i) => i.hidden);
  const goalGroups = groupByCategory(shown(goals), day.categories);
  const measureGroups = groupByCategory(shown(measures), day.categories);
  const hiddenGoals = tucked(goals);
  const setValueOf = (m: Measurement) => (v: string) => update((d) => ({ ...d, values: new Map(d.values).set(m.id, v) }));
  const measureRow = (m: Measurement, badge?: Category | null) => {
    const value = draft.values.get(m.id) ?? '';
    const setValue = setValueOf(m);
    return (
      <div key={m.id} className="px-measure" data-state={stateOf(m, value)}>
        <button type="button" className="px-measure-open" onClick={() => setSheet(m)}>
          <span className="px-dot" aria-hidden="true" />
          <span className="px-measure-text">
            <span className="px-measure-name">{badge && <CatBadge c={badge} small />}{m.name}</span>
            <span className="px-measure-sub">{m.targetLabel || m.unit}</span>
          </span>
        </button>
        <div className="px-stepper">
          <button type="button" aria-label={`${text(language, 'Diminuer', 'Decrease')} ${m.name}`} onClick={() => setValue(stepValue(m, value, -1))}><Minus /></button>
          <ValueEntry m={m} value={value} onChange={setValue} />
          <button type="button" aria-label={`${text(language, 'Augmenter', 'Increase')} ${m.name}`} onClick={() => setValue(stepValue(m, value, 1))}><Plus /></button>
        </div>
        <DefinitionAction
          label={`${text(language, 'Modifier', 'Edit')} ${m.name}`}
          onClick={() => openDefinition('measurement', m.id)}
          busy={definitionLoading}
        />
      </div>
    );
  };
  const scaleRow = (m: Measurement) => {
    const value = draft.values.get(m.id) ?? '';
    const category = categoryOf(m.categoryId);
    return (
      <div key={m.id} className="px-hero" data-set={value !== '' || undefined}>
        <div className="px-hero-head">
          <h3>{category && <CatBadge c={category} small />}{m.name}</h3>
          <DefinitionAction
            label={`${text(language, 'Modifier', 'Edit')} ${m.name}`}
            onClick={() => openDefinition('scale', m.id)}
            busy={definitionLoading}
          />
        </div>
        <Segments name={`scale-${m.id}`} label={m.name} large options={m.scale} value={value} onChange={setValueOf(m)} direction={m.scaleDirection} />
      </div>
    );
  };

  return (
    <>
      <main id="main" className="px-page">
        <Header day={day} save={save} onRetry={runSave} onPick={go} />
        {definitionError && <p className="px-definition-error" role="alert">{definitionError}</p>}

        <AnimatePresence initial={false} custom={direction} mode="wait">
          <motion.div
            key={day.date}
            className="px-body"
            custom={direction}
            variants={{
              enter: (dir: number) => ({ opacity: 0, x: dir * slide }),
              center: { opacity: 1, x: 0 },
              exit: (dir: number) => ({ opacity: 0, x: -dir * slide }),
            }}
            initial="enter"
            animate="center"
            exit="exit"
            transition={{ duration: 0.22, ease: EASE_OUT }}
            drag={reduce || fine || definitionLoading ? false : 'x'}
            dragDirectionLock
            dragConstraints={{ left: 0, right: 0 }}
            dragElastic={0.18}
            onDragEnd={onDragEnd}
          >
            <section className="px-section" aria-labelledby="px-habits">
              <div className="px-section-head">
                <h2 id="px-habits">{text(language, 'Habitudes', 'Habits')}</h2>
                <div className="px-section-actions">
                  <DefinitionAction
                    add
                    label={text(language, 'Ajouter une habitude', 'Add habit')}
                    onClick={() => openDefinition('habit')}
                    busy={definitionLoading}
                  />
                </div>
              </div>
              {daily.length > 0 && (() => {
                const pct = Math.round((doneCount / daily.length) * 100);
                return (
                  <div className="ds-card px-score">
                    <span className="ds-score">{pct}<small>%</small></span>
                    <span className="ds-row-main">
                      <span className="ds-row-title">{doneCount} {text(language, 'sur', 'of')} {daily.length} {text(language, 'objectifs du jour', 'daily goals')}</span>
                      <span className="ds-track" data-p={Math.round(pct / 5) * 5} aria-hidden="true"><b /></span>
                    </span>
                  </div>
                );
              })()}
              {goals.length === 0 && <div className="px-list"><p className="px-empty">{text(language, 'Aucune habitude active pour cette date.', 'No active habit for this date.')}</p></div>}
              <Groups name="habits" groups={goalGroups} count={(items) => {
                const d = items.filter((h) => h.period === 'day');
                return d.length > 0 ? `${d.filter((h) => draft.done.has(h.id)).length}/${d.length}` : '';
              }}>
                {(items) => items.map((h) => row(h))}
              </Groups>
              <Tucked
                id="px-tucked-habits"
                done={hiddenGoals.filter((h) => draft.done.has(h.id)).length}
                total={hiddenGoals.length}
                reduce={!!reduce}
              >
                {hiddenGoals.map((h) => row(h, categoryOf(h.categoryId)))}
              </Tucked>
            </section>

            {suivis.length > 0 && (
              <section className="px-section px-suivis" aria-labelledby="px-suivis">
                <div className="px-section-head">
                  <h2 id="px-suivis">{text(language, 'Suivis', 'Tracking')}</h2>
                  <p className="px-count">{text(language, 'Hors score', 'Not scored')}</p>
                </div>
                {shown(suivis).length > 0 && (
                  <div className="px-list">
                    {shown(suivis).map((h) => row(h, categoryOf(h.categoryId)))}
                  </div>
                )}
                <Tucked id="px-tucked-suivis" done={tucked(suivis).filter((h) => draft.done.has(h.id)).length} total={tucked(suivis).length} reduce={!!reduce}>
                  {tucked(suivis).map((h) => row(h, categoryOf(h.categoryId)))}
                </Tucked>
              </section>
            )}

            <section className="px-section" aria-labelledby="px-measures">
              <div className="px-section-head">
                <h2 id="px-measures">{text(language, 'Mesures', 'Measurements')}</h2>
                <div className="px-section-actions">
                  <p className="px-count">{filled} {text(language, 'sur', 'of')} {measures.length}</p>
                  <DefinitionAction
                    add
                    label={text(language, 'Ajouter une mesure', 'Add measurement')}
                    onClick={() => openDefinition('measurement')}
                    busy={definitionLoading}
                  />
                </div>
              </div>
              {measures.length === 0 && <div className="px-list"><p className="px-empty">{text(language, 'Aucune mesure active.', 'No active measurement.')}</p></div>}
              <Groups name="measures" groups={measureGroups} count={(items) => `${items.filter(has).length}/${items.length}`}>
                {(items) => items.map((m) => measureRow(m))}
              </Groups>
              <Tucked id="px-tucked-measures" done={tucked(measures).filter(has).length} total={tucked(measures).length} reduce={!!reduce}>
                {tucked(measures).map((m) => measureRow(m, categoryOf(m.categoryId)))}
              </Tucked>
            </section>

            <section className="px-section" aria-labelledby="px-felt">
              <div className="px-section-head">
                <h2 id="px-felt">{text(language, 'Ressenti', 'Feelings')}</h2>
                <div className="px-section-actions">
                  <p className="px-count">{felt} {text(language, 'sur', 'of')} {scales.length}</p>
                  <DefinitionAction
                    add
                    label={text(language, 'Ajouter une échelle', 'Add scale')}
                    onClick={() => openDefinition('scale')}
                    busy={definitionLoading}
                  />
                </div>
              </div>
              {scales.length === 0 && <div className="px-list"><p className="px-empty">{text(language, 'Aucune échelle active.', 'No active scale.')}</p></div>}
              {shown(scales).length > 0 && <div className="px-list">{shown(scales).map(scaleRow)}</div>}
              <Tucked id="px-tucked-scales" done={tucked(scales).filter(has).length} total={tucked(scales).length} reduce={!!reduce}>
                {tucked(scales).map(scaleRow)}
              </Tucked>
            </section>
          </motion.div>
        </AnimatePresence>
      </main>

      <Sheet item={sheet} onClose={() => setSheet(null)} title={(m) => m.name}>
        {(m) => (
          <MeasureSheetBody
            m={m}
            value={draft.values.get(m.id) ?? ''}
            onChange={(v) => update((d) => ({ ...d, values: new Map(d.values).set(m.id, v) }))}
          />
        )}
      </Sheet>

      <Sheet
        item={definition}
        onClose={() => setDefinition(null)}
        title={(item) => item.isNew
          ? item.kind === 'habit'
            ? text(language, 'Nouvelle habitude', 'New habit')
            : item.kind === 'measurement'
              ? text(language, 'Nouvelle mesure', 'New measurement')
              : text(language, 'Nouvelle échelle', 'New scale')
          : item.kind === 'habit' ? item.habit.name : item.m.name}
        form
      >
        {(item) => item.kind === 'habit'
          ? <HabitForm key={item.isNew ? 'new-habit' : item.habit.id} habit={item.habit} isNew={item.isNew} data={item.data} onSaved={definitionSaved} />
          : item.kind === 'measurement'
            ? <MeasurementForm key={item.isNew ? 'new-measurement' : item.m.id} m={item.m} isNew={item.isNew} onSaved={definitionSaved} />
            : <ScaleForm key={item.isNew ? 'new-scale' : item.m.id} m={item.m} isNew={item.isNew} onSaved={definitionSaved} />}
      </Sheet>
    </>
  );
}

// Hidden items of a section, folded under a "Masqués" drop-down that
// starts closed. The chip shows how many are done, so nothing is forgotten.
function Tucked({ id, done, total, reduce, children }: {
  id: string; done: number; total: number; reduce: boolean; children: ReactNode;
}) {
  const { language } = useLanguage();
  const [open, setOpen] = useState(false);
  // Stays fused to the list until the close animation ends.
  const [fused, setFused] = useState(false);
  if (total === 0) return null;
  const complete = done === total;
  return (
    <div className="px-tucked" data-open={open || undefined} data-fused={open || fused || undefined}>
      <button type="button" className="px-tucked-toggle" aria-expanded={open} aria-controls={id} onClick={() => { setFused(true); setOpen(!open); }}>
        <EyeSwap open={open} />
        <span className="px-tucked-label">{text(language, 'Masqués', 'Hidden')}</span>
        <span className="px-tucked-count" data-complete={complete || undefined}>
          {done}/{total}<span className="visually-hidden"> {text(language, 'faits', 'completed')}</span>
        </span>
        <svg className="px-tucked-chevron" viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
      </button>
      <AnimatePresence initial={false} onExitComplete={() => setFused(false)}>
        {open && (
          <motion.div
            id={id}
            className="px-tucked-body"
            initial={reduce ? { opacity: 0 } : { opacity: 0, height: 0 }}
            animate={reduce ? { opacity: 1 } : { opacity: 1, height: 'auto' }}
            exit={reduce ? { opacity: 0 } : { opacity: 0, height: 0 }}
            transition={{ duration: 0.26, ease: EASE_OUT }}
          >
            <motion.div
              className="px-list"
              initial={reduce ? false : { y: -6 }}
              animate={{ y: 0 }}
              transition={{ duration: 0.26, ease: EASE_OUT }}
            >
              {children}
            </motion.div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

// Category sub-groups inside a section. With no category in use, it is the
// plain list, exactly as before categories existed.
function Groups<T>({ name, groups, count, children }: {
  name: string; groups: Group<T>[]; count: (items: T[]) => string; children: (items: T[]) => ReactNode;
}) {
  const { language } = useLanguage();
  if (groups.length === 0) return null;
  if (groups.length === 1 && groups[0].category === null) return <div className="px-list">{children(groups[0].items)}</div>;
  return (
    <div className="px-groups">
      {groups.map(({ category, items }) => {
        const id = `px-${name}-${category?.id ?? 'none'}`;
        const tally = count(items);
        return (
          <div key={category?.id ?? 'none'} className="px-group" data-color={category?.color} role="group" aria-labelledby={id}>
            <div className="px-group-head">
              {category && <CatBadge c={category} small />}
              <h3 id={id}>{category?.name ?? text(language, UNCATEGORIZED, 'Uncategorized')}</h3>
              {tally && <span className="px-group-count">{tally}</span>}
            </div>
            <div className="px-list">{children(items)}</div>
          </div>
        );
      })}
    </div>
  );
}

function DefinitionAction({ label, onClick, busy, add }: { label: string; onClick: () => void; busy: boolean; add?: boolean }) {
  return (
    <button
      type="button"
      className={`px-definition-action${add ? ' is-add' : ''}`}
      aria-label={label}
      aria-busy={busy || undefined}
      disabled={busy}
      onClick={onClick}
    >
      <span aria-hidden="true">{add ? <Plus /> : <Pencil />}</span>
    </button>
  );
}

function HabitRow({ h, checked, onToggle, onEdit, editing, badge, reduce }: {
  h: Habit; checked: boolean; onToggle: () => void; onEdit: () => void; editing: boolean; badge?: Category | null; reduce: boolean;
}) {
  const { language } = useLanguage();
  const periodic = !h.suivi && h.period !== 'day';
  const progress = h.periodDone + (checked ? 1 : 0);
  const reached = progress >= h.target;
  return (
    <div className={`px-habit${h.suivi ? ' is-suivi' : ''}`}>
      <label className="px-habit-toggle">
        <input type="checkbox" checked={checked} onChange={onToggle} />
        <motion.span
          className="px-check"
          data-checked={checked || undefined}
          aria-hidden="true"
          animate={reduce ? undefined : { scale: checked ? [1, 1.12, 1] : 1 }}
          transition={{ duration: 0.28, ease: EASE_OUT }}
        >
          <svg viewBox="0 0 24 24">
            <motion.path
              d="m6 12.5 4 4 8-9"
              initial={false}
              animate={{ pathLength: checked ? 1 : 0, opacity: checked ? 1 : 0 }}
              transition={{ duration: reduce ? 0 : 0.22, ease: EASE_OUT }}
            />
          </svg>
        </motion.span>
        <span className="px-habit-text">
          <span className="px-habit-name">{badge && <CatBadge c={badge} small />}{h.name}</span>
          {h.criterion && <span className="px-habit-criterion">{h.criterion}</span>}
        </span>
        {periodic && (
          <span className="px-period" data-reached={reached || undefined}>
            <span className="visually-hidden">{h.period === 'week' ? text(language, 'Cette semaine', 'This week') : text(language, 'Ce mois', 'This month')} : </span>
            {progress}/{h.target}{reached ? ' ✓' : ` ${h.period === 'week' ? text(language, 'sem.', 'wk') : text(language, 'mois', 'mo')}`}
          </span>
        )}
      </label>
      <DefinitionAction label={`${text(language, 'Modifier', 'Edit')} ${h.name}`} onClick={onEdit} busy={editing} />
    </div>
  );
}

function Header({ day, save, onRetry, onPick }: { day: Day; save: SaveState; onRetry: () => void; onPick: (date: string) => void }) {
  const { language } = useLanguage();
  const status = { saved: text(language, 'Enregistrée', 'Saved'), empty: text(language, 'À compléter', 'To complete'), dirty: text(language, 'Modifiée', 'Changed'), saving: text(language, 'Enregistrement…', 'Saving…'), error: text(language, 'Non enregistrée · ', 'Not saved · ') }[save];
  return (
    <header className="px-head">
      <div className="px-head-row">
        <div className="px-date-block">
          <div className="px-eyebrow-row">
            <p className="px-eyebrow">{day.eyebrow}</p>
            {day.date !== day.today && (
              <button type="button" className="px-today-link" onClick={() => onPick(day.today)}>
                {text(language, 'Aujourd’hui', 'Today')} <span aria-hidden="true">→</span>
              </button>
            )}
          </div>
          <div className="px-title-row">
            <div className="px-date">
              <h1 className="px-title">{day.label}</h1>
              <input
                className="px-date-input"
                aria-label={text(language, 'Choisir une autre date', 'Choose another date')}
                type="date"
                value={day.date}
                max={day.today}
                onChange={(e) => e.target.value && e.target.checkValidity() && onPick(e.target.value)}
                onClick={(e) => { try { e.currentTarget.showPicker?.(); } catch { /* not allowed */ } }}
              />
            </div>
            <nav className="px-day-steps" aria-label={text(language, 'Changer de journée', 'Change day')}>
              <button type="button" aria-label={text(language, 'Journée précédente', 'Previous day')} onClick={() => onPick(day.previous)}><Chevron /></button>
              {day.canGoNext && <button type="button" aria-label={text(language, 'Journée suivante', 'Next day')} onClick={() => onPick(day.next)}><Chevron /></button>}
            </nav>
          </div>
        </div>
        <p className="px-status" data-status={save} role="status" aria-live="polite">
          <span className="px-status-dot" aria-hidden="true" />
          <span>{status}{save === 'error' && <button type="button" onClick={onRetry}>{text(language, 'Réessayer', 'Try again')}</button>}</span>
        </p>
      </div>
      <nav className="px-week" aria-label={text(language, 'Semaine', 'Week')}>
        {day.week.map((w) => (
          <button
            key={w.date}
            type="button"
            className="px-week-day"
            disabled={w.future}
            aria-label={w.label}
            aria-current={w.selected ? 'date' : undefined}
            data-today={w.today || undefined}
            onClick={() => onPick(w.date)}
          >
            {w.selected && <motion.span layoutId="px-week-pill" className="px-week-pill" transition={{ type: 'spring', duration: 0.35, bounce: 0.15 }} />}
            <span className="px-week-letter">{w.letter}</span>
            <span className="px-week-num">{w.number}</span>
            <span className="px-week-dot" data-saved={w.saved || undefined} aria-hidden="true" />
          </button>
        ))}
      </nav>
    </header>
  );
}

// Numbers get big −/+ buttons and a field to type the value.
function MeasureSheetBody({ m, value, onChange }: { m: Measurement; value: string; onChange: (v: string) => void }) {
  const { language } = useLanguage();
  return (
    <>
      {m.targetLabel && <p className="px-sheet-target">{m.targetLabel}</p>}
      <div className="px-sheet-value">
        <ValueEntry m={m} value={value} onChange={onChange} big />
        {m.unit && <span className="px-sheet-unit">{m.unit}</span>}
      </div>
      <div className="px-sheet-stepper">
        <button type="button" aria-label={`${text(language, 'Diminuer', 'Decrease')} ${m.name}`} onClick={() => onChange(stepValue(m, value, -1))}><Minus /></button>
        <button type="button" aria-label={`${text(language, 'Augmenter', 'Increase')} ${m.name}`} onClick={() => onChange(stepValue(m, value, 1))}><Plus /></button>
      </div>
      {m.hint && <Drawer.Description className="px-sheet-hint">{m.hint}</Drawer.Description>}
      <div className="px-sheet-actions">
        <button type="button" className="px-sheet-clear" onClick={() => onChange('')}>{text(language, 'Effacer', 'Clear')}</button>
        <Drawer.Close className="primary-action">OK</Drawer.Close>
      </div>
    </>
  );
}
