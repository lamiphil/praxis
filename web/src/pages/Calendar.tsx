import { useRef } from 'react';
import { AnimatePresence, motion, useReducedMotion, type PanInfo } from 'motion/react';
import { Link, PageState } from '../chrome';
import { useArrowKeys, useFinePointer, useQuery, useResource, useTitle } from '../hooks';
import { navigate, useLocation } from '../router';
import { EASE_OUT } from '../ui';
import { text, useLanguage } from '../i18n';

type Cell = { label?: string; day: number; date: string; status: string; future: boolean; today: boolean; score: number };

// Five tint steps for the share of daily goals done; none when unsaved.
const scoreStep = (score: number) => (score < 0 ? undefined : String(Math.min(4, Math.floor(score / 25))));
type Month = { month: string; monthLabel: string; previous: string; next: string; canGoNext: boolean; cells: Cell[] };

export function CalendarPage() {
  const { language } = useLanguage();
  useTitle(text(language, 'Calendrier', 'Calendar'));
  const month = useQuery(useLocation()).get('month') ?? '';
  const { data, error } = useResource<Month>(`/api/calendar${month ? `?month=${encodeURIComponent(month)}` : ''}`);
  const reduce = useReducedMotion();
  const shown = useRef('');
  const direction = data && shown.current && data.month !== shown.current ? (data.month > shown.current ? 1 : -1) : 0;
  if (data) shown.current = data.month;
  const fine = useFinePointer();
  const go = (target: string) => navigate(`/calendar?month=${target}`);
  useArrowKeys(
    () => { if (data) go(data.previous); },
    () => { if (data?.canGoNext) go(data.next); },
    data !== undefined && data !== null,
  );
  if (!data) return <PageState error={error} />;

  const onDragEnd = (_: unknown, { offset, velocity }: PanInfo) => {
    if (Math.abs(offset.x) < 60 && Math.abs(velocity.x) < 400) return;
    if (offset.x < 0 && data.canGoNext) go(data.next);
    if (offset.x > 0) go(data.previous);
  };
  const slide = reduce ? 0 : 24;

  const past = data.cells.filter((c) => c.date && !c.future);
  const saved = past.filter((c) => c.status !== 'missing');
  const scored = past.filter((c) => c.score >= 0);
  const average = scored.length ? Math.round(scored.reduce((sum, c) => sum + c.score, 0) / scored.length) : -1;
  const perfect = scored.filter((c) => c.score >= 100).length;
  const back = <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m15 18-6-6 6-6" /></svg>;
  const forward = <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>;

  return (
    <main id="main" className="set-page cal-page">
      <header className="ds-head">
        <div>
          <p className="ds-eyebrow">{text(language, 'Calendrier', 'Calendar')}</p>
          <h1 className="ds-title">{data.monthLabel}</h1>
        </div>
        <nav className="cal-nav" aria-label={text(language, 'Changer de mois', 'Change month')}>
          <Link className="ds-icon-btn" href={`/calendar?month=${data.previous}`} aria-label={text(language, 'Mois précédent', 'Previous month')}>{back}</Link>
          {data.canGoNext
            ? <Link className="ds-icon-btn" href={`/calendar?month=${data.next}`} aria-label={text(language, 'Mois suivant', 'Next month')}>{forward}</Link>
            : <span className="ds-icon-btn is-off" aria-hidden="true">{forward}</span>}
        </nav>
      </header>

      <div className="ds-stats cal-stats">
        <div className="ds-stat"><b>{average < 0 ? '—' : average}{average >= 0 && <small>%</small>}</b><span>{text(language, 'objectifs du jour', 'daily goals')}</span></div>
        <div className="ds-stat"><b>{saved.length}</b><span>{text(language, 'jours saisis', 'days saved')}</span></div>
        <div className="ds-stat"><b>{perfect}</b><span>{text(language, 'jours parfaits', 'perfect days')}</span></div>
      </div>

      <div className="ds-card cal-card">
        <div className="cal-week" aria-hidden="true">
          {(language === 'fr' ? ['L', 'M', 'M', 'J', 'V', 'S', 'D'] : ['M', 'T', 'W', 'T', 'F', 'S', 'S']).map((d, i) => <span key={i}>{d}</span>)}
        </div>
        <AnimatePresence initial={false} custom={direction} mode="wait">
          <motion.div
            key={data.month}
            className="cal-grid"
            custom={direction}
            initial={{ opacity: 0, x: direction * slide }}
            animate={{ opacity: 1, x: 0 }}
            exit={{ opacity: 0, x: -direction * slide }}
            transition={{ duration: 0.22, ease: EASE_OUT }}
            drag={reduce || fine ? false : 'x'}
            dragDirectionLock
            dragConstraints={{ left: 0, right: 0 }}
            dragElastic={0.18}
            onDragEnd={onDragEnd}
          >
            {data.cells.map((cell, index) => {
              if (!cell.date) return <span key={`blank-${index}`} className="cal-day is-blank" aria-hidden="true" />;
              if (cell.future) return <span key={cell.date} className="cal-day is-future" aria-hidden="true">{cell.day}</span>;
              return (
                <Link
                  key={cell.date}
                  className="cal-day"
                  data-status={cell.status}
                  data-score={scoreStep(cell.score)}
                  href={`/day?date=${cell.date}`}
                  aria-label={cell.label}
                  aria-current={cell.today ? 'date' : undefined}
                >
                  {cell.day}
                </Link>
              );
            })}
          </motion.div>
        </AnimatePresence>
        <div className="cal-legend" aria-hidden="true">
          <span className="cal-legend-scale">{text(language, 'Moins', 'Less')}<i /><i data-score="1" /><i data-score="2" /><i data-score="3" /><i data-score="4" />{text(language, 'Plus', 'More')}</span>
          <span><i className="is-partial" />{text(language, 'Échelles incomplètes', 'Incomplete scales')}</span>
        </div>
      </div>
      <p className="ds-hint cal-hint">{text(language, 'La teinte montre la part des objectifs quotidiens faits. Touche un jour pour l’ouvrir.', 'The tint shows the share of daily goals done. Tap a day to open it.')}</p>
    </main>
  );
}
