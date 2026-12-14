import { useEffect, useState } from 'react';
import { Chevron, Link, PageState } from '../chrome';
import { text, useLanguage } from '../i18n';
import { useResource, useTitle } from '../hooks';

type Settings = { pushAvailable: boolean; vapidPublicKey: string };

export function SettingsPage() {
  const { language, setLanguage } = useLanguage();
  useTitle(text(language, 'Réglages', 'Settings'));
  const { data, error } = useResource<Settings>('/api/settings');
  if (!data) return <PageState error={error} />;
  return (
    <main id="main" className="set-page">
      <div className="set-head"><h1>{text(language, 'Réglages', 'Settings')}</h1></div>

      <h2 className="set-group">{text(language, 'Suivi', 'Tracking')}</h2>
      <nav className="px-list" aria-label={text(language, 'Suivi', 'Tracking')}>
        <Link className="set-row" href="/habits"><span className="set-row-name">{text(language, 'Habitudes', 'Habits')}</span><span className="set-row-meta">{text(language, 'À cocher', 'Check off')}</span><Chevron /></Link>
        <Link className="set-row" href="/measurements"><span className="set-row-name">{text(language, 'Mesures', 'Measurements')}</span><span className="set-row-meta">{text(language, 'Avec − et +', 'With − and +')}</span><Chevron /></Link>
        <Link className="set-row" href="/scales"><span className="set-row-name">{text(language, 'Échelles', 'Scales')}</span><span className="set-row-meta">{text(language, 'Une note', 'A rating')}</span><Chevron /></Link>
        <Link className="set-row" href="/categories"><span className="set-row-name">{text(language, 'Catégories', 'Categories')}</span><span className="set-row-meta">{text(language, 'Pour regrouper', 'For grouping')}</span><Chevron /></Link>
      </nav>

      <h2 className="set-group">{text(language, 'Langue', 'Language')}</h2>
      <div className="px-list language-selector" role="group" aria-label={text(language, 'Choisir la langue', 'Choose language')}>
        <button type="button" aria-pressed={language === 'fr'} onClick={() => setLanguage('fr')}>Français</button>
        <button type="button" aria-pressed={language === 'en'} onClick={() => setLanguage('en')}>English</button>
      </div>

      <h2 className="set-group">{text(language, 'Rappel', 'Reminder')}</h2>
      <div className="px-list">
        <Reminder available={data.pushAvailable} vapidKey={data.vapidPublicKey} />
      </div>

      <h2 className="set-group">{text(language, 'Données', 'Data')}</h2>
      <div className="px-list">
        <a className="set-row" href="/export.csv" download><span className="set-row-name">{text(language, 'Exporter les habitudes', 'Export habits')}</span><span className="set-row-meta">CSV</span><Download /></a>
        <a className="set-row" href="/measurements.csv" download><span className="set-row-name">{text(language, 'Exporter les mesures', 'Export measurements')}</span><Download /></a>
      </div>

      <form method="post" action="/logout" className="px-list set-logout">
        <button className="set-row" type="submit"><span className="set-row-name">{text(language, 'Se déconnecter', 'Sign out')}</span></button>
      </form>
      <footer className="settings-version">Praxis v0.15.0</footer>
    </main>
  );
}

const Download = () => <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 15V3M7 10l5 5 5-5M5 21h14" /></svg>;

function vapidBytes(value: string) {
  const padding = '='.repeat((4 - (value.length % 4)) % 4);
  const binary = atob((value + padding).replace(/-/g, '+').replace(/_/g, '/'));
  return Uint8Array.from(binary, (character) => character.charCodeAt(0));
}

async function postSubscription(path: string, body: unknown) {
  const response = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  if (response.status !== 204) throw new Error(`HTTP ${response.status}`);
}

const supported = () => 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

// Same flow as static/push.js: re-sync an existing subscription on load,
// then toggle it per device.
function Reminder({ available, vapidKey }: { available: boolean; vapidKey: string }) {
  const { language } = useLanguage();
  const [registration, setRegistration] = useState<ServiceWorkerRegistration | null>(null);
  const [subscription, setSubscription] = useState<PushSubscription | null>(null);
  const [status, setStatus] = useState('');
  const unsupported = !supported() ? text(language, 'Sur iPhone, ajoute d’abord Praxis à l’écran d’accueil.', 'On iPhone, add Praxis to the Home Screen first.') : '';
  const [busy, setBusy] = useState(!supported());

  useEffect(() => {
    if (!available || !supported()) return;
    (async () => {
      const reg = await navigator.serviceWorker.register('/sw.js', { scope: '/' });
      const existing = await reg.pushManager.getSubscription();
      setRegistration(reg);
      setSubscription(existing);
      if (existing) {
        try {
          await postSubscription('/push/subscribe', existing.toJSON());
          setStatus('');
        } catch (e) {
          setStatus(`${text(language, 'Non synchronisé', 'Not synchronized')}: ${(e as Error).message}`);
        }
      } else setStatus('');
    })().catch((e) => setStatus(`${text(language, 'Notifications indisponibles', 'Notifications unavailable')}: ${(e as Error).message}`));
  }, [available, language]);

  const toggle = async () => {
    if (!registration) return;
    setBusy(true);
    try {
      if (subscription) {
        await postSubscription('/push/unsubscribe', { endpoint: subscription.endpoint });
        await subscription.unsubscribe();
        setSubscription(null);
        setStatus('');
      } else {
        if ((await Notification.requestPermission()) !== 'granted') throw new Error(text(language, 'permission refusée', 'permission denied'));
        const created = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: vapidBytes(vapidKey) });
        try {
          await postSubscription('/push/subscribe', created.toJSON());
        } catch (e) {
          await created.unsubscribe();
          throw e;
        }
        setSubscription(created);
        setStatus('');
      }
    } catch (e) {
      setStatus(`${text(language, 'Impossible', 'Unable to update')}: ${(e as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const on = subscription !== null;
  return (
    <div className="set-row set-switch-row">
      <span className="set-row-text">
        <span className="set-row-name" id="reminder-label">{text(language, 'Rappel à 20 h', '8 PM reminder')}</span>
        <span className="set-row-sub" aria-live="polite">
          {!available ? text(language, 'Indisponible sur ce serveur', 'Unavailable on this server') : status || unsupported || text(language, 'S’il reste des mesures à remplir · cet appareil', 'If measurements remain · this device')}
        </span>
      </span>
      <button
        type="button"
        role="switch"
        className="set-switch"
        aria-checked={on}
        aria-labelledby="reminder-label"
        onClick={toggle}
        disabled={!available || busy || !registration}
      >
        <span aria-hidden="true" />
      </button>
    </div>
  );
}
