import { useEffect, useState } from 'react';
import { Chevron, Link, PageState } from '../chrome';
import { useResource, useTitle } from '../hooks';

type Settings = { pushAvailable: boolean; vapidPublicKey: string };

export function SettingsPage() {
  useTitle('Réglages');
  const { data, error } = useResource<Settings>('/api/settings');
  if (!data) return <PageState error={error} />;
  return (
    <main id="main" className="set-page">
      <div className="set-head"><h1>Réglages</h1></div>

      <h2 className="set-group">Suivi</h2>
      <nav className="px-list" aria-label="Suivi">
        <Link className="set-row" href="/habits"><span className="set-row-name">Habitudes</span><span className="set-row-meta">À cocher</span><Chevron /></Link>
        <Link className="set-row" href="/measurements"><span className="set-row-name">Mesures</span><span className="set-row-meta">Avec − et +</span><Chevron /></Link>
        <Link className="set-row" href="/scales"><span className="set-row-name">Échelles</span><span className="set-row-meta">Une note</span><Chevron /></Link>
        <Link className="set-row" href="/categories"><span className="set-row-name">Catégories</span><span className="set-row-meta">Pour regrouper</span><Chevron /></Link>
      </nav>

      <h2 className="set-group">Rappel</h2>
      <div className="px-list">
        <Reminder available={data.pushAvailable} vapidKey={data.vapidPublicKey} />
      </div>

      <h2 className="set-group">Données</h2>
      <div className="px-list">
        <a className="set-row" href="/export.csv" download><span className="set-row-name">Exporter les habitudes</span><span className="set-row-meta">CSV</span><Download /></a>
        <a className="set-row" href="/measurements.csv" download><span className="set-row-name">Exporter les mesures</span><span className="set-row-meta">CSV</span><Download /></a>
      </div>

      <form method="post" action="/logout" className="px-list set-logout">
        <button className="set-row" type="submit"><span className="set-row-name">Se déconnecter</span></button>
      </form>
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
  const [registration, setRegistration] = useState<ServiceWorkerRegistration | null>(null);
  const [subscription, setSubscription] = useState<PushSubscription | null>(null);
  const [status, setStatus] = useState(supported() ? '' : 'Sur iPhone, ajoute d’abord Praxis à l’écran d’accueil.');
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
          setStatus(`Non synchronisé : ${(e as Error).message}`);
        }
      } else setStatus('');
    })().catch((e) => setStatus(`Notifications indisponibles: ${(e as Error).message}`));
  }, [available]);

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
        if ((await Notification.requestPermission()) !== 'granted') throw new Error('permission refusée');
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
      setStatus(`Impossible : ${(e as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  const on = subscription !== null;
  return (
    <div className="set-row set-switch-row">
      <span className="set-row-text">
        <span className="set-row-name" id="reminder-label">Rappel à 20 h</span>
        <span className="set-row-sub" aria-live="polite">
          {!available ? 'Indisponible sur ce serveur' : status || 'S’il reste des mesures à remplir · cet appareil'}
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
