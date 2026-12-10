import type { ReactNode } from 'react';
import { TabBar } from './chrome';
import { DayPage } from './pages/Day';
import { useLocation } from './router';

const ROUTES: Record<string, { tab: string; Page: () => ReactNode }> = {
  '/app/day': { tab: 'day', Page: DayPage },
};

export function App() {
  const path = useLocation().split('?')[0];
  const route = ROUTES[path];
  if (!route) {
    return (
      <>
        <TabBar current="" />
        <main className="px-page"><p className="px-empty">Page introuvable. <a href="/app/day">Retour à la Journée</a></p></main>
      </>
    );
  }
  return (
    <>
      <TabBar current={route.tab} />
      <route.Page />
    </>
  );
}
