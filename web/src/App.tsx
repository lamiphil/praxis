import type { ReactNode } from 'react';
import { TabBar } from './chrome';
import { CalendarPage } from './pages/Calendar';
import { DayPage } from './pages/Day';
import { HabitsPage } from './pages/Habits';
import { MeasurementsPage } from './pages/Measurements';
import { ScalesPage } from './pages/Scales';
import { SettingsPage } from './pages/Settings';
import { TrendsPage } from './pages/Trends';
import { useLocation } from './router';

type Route = { tab: string; exact: boolean; Page: () => ReactNode };

const ROUTES: Record<string, Route> = {
  '/app/day': { tab: 'day', exact: true, Page: DayPage },
  '/app/calendar': { tab: 'calendar', exact: true, Page: CalendarPage },
  '/app/trends': { tab: 'trends', exact: true, Page: TrendsPage },
  '/app/settings': { tab: 'settings', exact: true, Page: SettingsPage },
  '/app/habits': { tab: 'settings', exact: false, Page: HabitsPage },
  '/app/measurements': { tab: 'settings', exact: false, Page: MeasurementsPage },
  '/app/scales': { tab: 'settings', exact: false, Page: ScalesPage },
};

export function App() {
  const path = useLocation().split('?')[0];
  const route = ROUTES[path];
  if (!route) {
    return (
      <>
        <TabBar current="" exact />
        <main id="main" className="page narrow"><p className="empty">Page introuvable. <a href="/app/day">Retour à la Journée</a></p></main>
      </>
    );
  }
  // Keyed by path so each page starts fresh and scroll resets.
  return (
    <>
      <TabBar current={route.tab} exact={route.exact} />
      <route.Page key={path} />
    </>
  );
}
