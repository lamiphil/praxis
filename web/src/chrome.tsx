import type { ReactNode } from 'react';
import { onLinkClick } from './router';

// In-app link: same-tab clicks change the page without a reload.
export function Link({ href, children, ...rest }: { href: string; children: ReactNode; className?: string; 'aria-label'?: string; 'aria-current'?: 'page' | 'true' | 'date' }) {
  return <a href={href} onClick={onLinkClick} {...rest}>{children}</a>;
}

type Tab = { key: string; label: string; href: string; icon: ReactNode };

// Icon paths from Lucide (ISC license), same as templates/partials.html.
const TABS: Tab[] = [
  { key: 'day', label: 'Journée', href: '/app/day', icon: <><rect x="3" y="3" width="18" height="18" rx="4" /><path d="m8.5 12 2.5 2.5 4.5-5" /></> },
  { key: 'calendar', label: 'Calendrier', href: '/app/calendar', icon: <><path d="M8 2v4M16 2v4" /><rect x="3" y="4" width="18" height="18" rx="3" /><path d="M3 10h18" /></> },
  { key: 'trends', label: 'Tendances', href: '/app/trends', icon: <><path d="m22 7-8.5 8.5-5-5L2 17" /><path d="M16 7h6v6" /></> },
  { key: 'settings', label: 'Réglages', href: '/app/settings', icon: <path d="M21 4h-7M10 4H3M21 12h-9M8 12H3M21 20h-5M12 20H3M14 2v4M8 10v4M16 18v4" /> },
];

// Same markup as templates/partials.html so style.css applies. `exact` is
// false on sub-pages (Habitudes under Réglages).
export function TabBar({ current, exact }: { current: string; exact: boolean }) {
  return (
    <>
      <a className="skip-link" href="#main">Aller au contenu</a>
      <header className="topbar">
        <Link className="brand" href="/app/day">Praxis</Link>
        <nav className="tabbar" aria-label="Navigation principale">
          {TABS.map((tab) => (
            <Link key={tab.key} href={tab.href} aria-current={tab.key === current ? (exact ? 'page' : 'true') : undefined}>
              <svg viewBox="0 0 24 24" aria-hidden="true">{tab.icon}</svg>
              <span>{tab.label}</span>
            </Link>
          ))}
        </nav>
      </header>
    </>
  );
}

export function BackLink() {
  return (
    <Link className="back-link" href="/app/settings">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m15 18-6-6 6-6" /></svg>Réglages
    </Link>
  );
}

export const Chevron = () => <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18 6-6-6-6" /></svg>;

export function PageState({ error, narrow = true }: { error: string; narrow?: boolean }) {
  return (
    <main id="main" className={`page${narrow ? ' narrow' : ''}`} aria-busy={!error}>
      {error && <p className="alert" role="alert">{error}</p>}
    </main>
  );
}
