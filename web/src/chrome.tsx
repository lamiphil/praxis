import type { ReactNode } from 'react';
import { useLanguage, text } from './i18n';
import { onLinkClick } from './router';

// In-app link: same-tab clicks change the page without a reload.
export function Link({ href, children, ...rest }: { href: string; children: ReactNode; className?: string; 'aria-label'?: string; 'aria-current'?: 'page' | 'true' | 'date' }) {
  return <a href={href} onClick={onLinkClick} {...rest}>{children}</a>;
}

type Tab = { key: string; label: string; href: string; icon: ReactNode };

// Icon paths from Lucide (ISC license), same as templates/partials.html.
const TABS: Omit<Tab, 'label'>[] = [
  { key: 'day', href: '/day', icon: <><rect x="3" y="3" width="18" height="18" rx="4" /><path d="m8.5 12 2.5 2.5 4.5-5" /></> },
  { key: 'calendar', href: '/calendar', icon: <><path d="M8 2v4M16 2v4" /><rect x="3" y="4" width="18" height="18" rx="3" /><path d="M3 10h18" /></> },
  { key: 'objectives', href: '/objectives', icon: <><circle cx="12" cy="12" r="9" /><circle cx="12" cy="12" r="5" /><circle cx="12" cy="12" r="1.2" /></> },
  { key: 'trends', href: '/trends', icon: <><path d="m22 7-8.5 8.5-5-5L2 17" /><path d="M16 7h6v6" /></> },
  { key: 'settings', href: '/settings', icon: <path d="M21 4h-7M10 4H3M21 12h-9M8 12H3M21 20h-5M12 20H3M14 2v4M8 10v4M16 18v4" /> },
];

// Same markup as templates/partials.html so style.css applies. `exact` is
// false on sub-pages (Habitudes under Réglages).
export function TabBar({ current, exact }: { current: string; exact: boolean }) {
  const { language } = useLanguage();
  const labels: Record<string, string> = {
    day: text(language, 'Journée', 'Day'), calendar: text(language, 'Calendrier', 'Calendar'), objectives: text(language, 'Objectifs', 'Objectives'),
    trends: text(language, 'Tendances', 'Trends'), settings: text(language, 'Réglages', 'Settings'),
  };
  return (
    <>
      <a className="skip-link" href="#main">{text(language, 'Aller au contenu', 'Skip to content')}</a>
      <header className="topbar">
        <Link className="brand" href="/day">Praxis</Link>
        <nav className="tabbar" aria-label={text(language, 'Navigation principale', 'Main navigation')}>
          {TABS.map((tab) => (
            <Link key={tab.key} href={tab.href} aria-current={tab.key === current ? (exact ? 'page' : 'true') : undefined}>
              <svg viewBox="0 0 24 24" aria-hidden="true">{tab.icon}</svg>
              <span>{labels[tab.key]}</span>
            </Link>
          ))}
        </nav>
      </header>
    </>
  );
}

export function BackLink() {
  const { language } = useLanguage();
  return (
    <Link className="back-link" href="/settings">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m15 18-6-6 6-6" /></svg>{text(language, 'Réglages', 'Settings')}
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
