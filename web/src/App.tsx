import type { ReactNode } from 'react';
import { TabBar } from './chrome';
import { CalendarPage } from './pages/Calendar';
import { CategoriesPage } from './pages/Categories';
import { DayPage } from './pages/Day';
import { HabitsPage } from './pages/Habits';
import { MeasurementsPage } from './pages/Measurements';
import { ObjectivesPage } from './pages/Objectives';
import { ScalesPage } from './pages/Scales';
import { SettingsPage } from './pages/Settings';
import { TrendsPage } from './pages/Trends';
import { useLanguage, text } from './i18n';
import { useLocation } from './router';

type Route = { tab: string; exact: boolean; Page: () => ReactNode };

const ROUTES: Record<string, Route> = {
  '/day': { tab: 'day', exact: true, Page: DayPage },
  '/calendar': { tab: 'calendar', exact: true, Page: CalendarPage },
  '/objectives': { tab: 'objectives', exact: true, Page: ObjectivesPage },
  '/trends': { tab: 'trends', exact: true, Page: TrendsPage },
  '/settings': { tab: 'settings', exact: true, Page: SettingsPage },
  '/habits': { tab: 'settings', exact: false, Page: HabitsPage },
  '/measurements': { tab: 'settings', exact: false, Page: MeasurementsPage },
  '/scales': { tab: 'settings', exact: false, Page: ScalesPage },
  '/categories': { tab: 'settings', exact: false, Page: CategoriesPage },
};

export function App() {
  const { language } = useLanguage();
  const path = useLocation().split('?')[0];
  const route = ROUTES[path];
  if (!route) {
    return (
      <>
        <TabBar current="" exact />
        <main id="main" className="page narrow"><p className="empty">{text(language, 'Page introuvable.', 'Page not found.')} <a href="/day">{text(language, 'Retour à la Journée', 'Back to Day')}</a></p></main>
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
