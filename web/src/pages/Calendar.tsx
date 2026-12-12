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

  return (
    <main id="main" className="page narrow">
      <header className="month-header">
        <Link className="icon-button" href={`/calendar?month=${data.previous}`} aria-label={text(language, 'Mois précédent', 'Previous month')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m15 18-6-6 6-6" /></svg>
        </Link>
        <div>
          <p className="eyebrow">{text(language, 'Historique', 'History')}</p>
          <h1>{data.monthLabel}</h1>
        </div>
        {data.canGoNext ? (
          <Link className="icon-button" href={`/calendar?month=${data.next}`} aria-label={text(language, 'Mois suivant', 'Next month')}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>
          </Link>
        ) : <span className="icon-button is-disabled" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="m9 18 6-6-6-6" /></svg></span>}
      </header>

      <AnimatePresence initial={false} custom={direction} mode="wait">
        <motion.div
          key={data.month}
          className="calendar"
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
          {(language === 'fr' ? ['Lun', 'Mar', 'Mer', 'Jeu', 'Ven', 'Sam', 'Dim'] : ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']).map((day) => <span key={day} className="weekday" aria-hidden="true">{day}</span>)}
          {data.cells.map((cell, index) => {
            if (!cell.date) return <span key={`blank-${index}`} className="calendar-day blank" aria-hidden="true" />;
            if (cell.future) {
              return <span key={cell.date} className="calendar-day future" aria-hidden="true"><span>{cell.day}</span><span className="mark" /></span>;
            }
            return (
              <Link
                key={cell.date}
                className={`calendar-day ${cell.status}${cell.today ? ' today' : ''}`}
                data-score={scoreStep(cell.score)}
                href={`/day?date=${cell.date}`}
                aria-label={cell.label}
                aria-current={cell.today ? 'date' : undefined}
              >
                <span>{cell.day}</span><span className="mark" aria-hidden="true" />
              </Link>
            );
          })}
        </motion.div>
      </AnimatePresence>
      <div className="legend" aria-hidden="true">
        <span className="legend-scale"><i className="swatch" data-score="1" /><i className="swatch" data-score="2" /><i className="swatch" data-score="4" /> {text(language, 'Objectifs du jour', 'Daily goals')}</span>
        <span><i className="swatch partial" /> {text(language, 'Échelles incomplètes', 'Incomplete scales')}</span>
        <span><i className="swatch" /> {text(language, 'Non enregistrée', 'Not saved')}</span>
      </div>
    </main>
  );
}
