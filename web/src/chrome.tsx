import type { ReactNode } from 'react';
import { onLinkClick } from './router';

type Tab = { key: string; label: string; href: string; inApp: boolean; icon: ReactNode };

// Pages not yet in the app still link to their HTML version.
const TABS: Tab[] = [
  { key: 'day', label: 'Journée', href: '/app/day', inApp: true, icon: <><rect x="3" y="3" width="18" height="18" rx="4" /><path d="m8.5 12 2.5 2.5 4.5-5" /></> },
  { key: 'calendar', label: 'Calendrier', href: '/calendar', inApp: false, icon: <><path d="M8 2v4M16 2v4" /><rect x="3" y="4" width="18" height="18" rx="3" /><path d="M3 10h18" /></> },
  { key: 'trends', label: 'Tendances', href: '/trends', inApp: false, icon: <><path d="m22 7-8.5 8.5-5-5L2 17" /><path d="M16 7h6v6" /></> },
  { key: 'settings', label: 'Réglages', href: '/settings', inApp: false, icon: <path d="M21 4h-7M10 4H3M21 12h-9M8 12H3M21 20h-5M12 20H3M14 2v4M8 10v4M16 18v4" /> },
];

// Same markup as templates/partials.html so style.css applies.
export function TabBar({ current }: { current: string }) {
  return (
    <header className="topbar">
      <a className="brand" href="/app/day" onClick={onLinkClick}>Praxis</a>
      <nav className="tabbar" aria-label="Navigation principale">
        {TABS.map((tab) => (
          <a key={tab.key} href={tab.href} aria-current={tab.key === current ? 'page' : undefined} onClick={tab.inApp ? onLinkClick : undefined}>
            <svg viewBox="0 0 24 24" aria-hidden="true">{tab.icon}</svg>
            <span>{tab.label}</span>
          </a>
        ))}
      </nav>
    </header>
  );
}
