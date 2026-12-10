import { useEffect, useState } from 'react';
import { Chevron, Link, PageState } from '../chrome';
import { useResource, useTitle } from '../hooks';

type Settings = { pushAvailable: boolean; vapidPublicKey: string };

export function SettingsPage() {
  useTitle('Réglages');
  const { data, error } = useResource<Settings>('/api/settings');
  if (!data) return <PageState error={error} />;
  return (
    <main id="main" className="page narrow">
      <header className="page-header">
        <h1>Réglages</h1>
      </header>

      <h2 className="group-label">Suivi</h2>
      <nav className="list-group" aria-label="Suivi">
        <Link className="list-row" href="/app/habits"><span><strong>Habitudes</strong><small>Ajouter, modifier, archiver, réordonner</small></span><Chevron /></Link>
        <Link className="list-row" href="/app/measurements"><span><strong>Mesures</strong><small>Valeurs continues du jour (sommeil, cafés, poids…)</small></span><Chevron /></Link>
        <Link className="list-row" href="/app/scales"><span><strong>Échelles</strong><small>Valeurs choisies dans une liste fixe (ex. 1, 2, 3, 5, 8, 13)</small></span><Chevron /></Link>
      </nav>

      <h2 className="group-label">Rappel</h2>
      <NotificationCard available={data.pushAvailable} vapidKey={data.vapidPublicKey} />

      <h2 className="group-label">Données</h2>
      <div className="list-group">
        <a className="list-row" href="/export.csv" download><span><strong>Exporter les habitudes</strong><small>Fichier CSV</small></span><Download /></a>
        <a className="list-row" href="/measurements.csv" download><span><strong>Exporter les mesures</strong><small>Fichier CSV</small></span><Download /></a>
      </div>

      <form method="post" action="/logout" className="list-group">
        <button className="list-row danger" type="submit">Se déconnecter</button>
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
function NotificationCard({ available, vapidKey }: { available: boolean; vapidKey: string }) {
  const [registration, setRegistration] = useState<ServiceWorkerRegistration | null>(null);
  const [subscription, setSubscription] = useState<PushSubscription | null>(null);
  const [status, setStatus] = useState(supported() ? '' : 'Ce navigateur ne prend pas en charge Web Push.');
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
          setStatus('Rappel actif sur cet appareil.');
        } catch (e) {
          setStatus(`Abonnement local actif, mais non synchronisé: ${(e as Error).message}`);
        }
      } else setStatus('Rappel inactif sur cet appareil.');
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
        setStatus('Rappel inactif sur cet appareil.');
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
        setStatus('Rappel actif sur cet appareil.');
      }
    } catch (e) {
      setStatus(`Impossible de modifier le rappel: ${(e as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="notification-card" aria-label="Notification à 20 h">
      <div>
        <h2>Notification à 20 h</h2>
        <p className="muted">Ce navigateur peut te rappeler, après 20 h, s’il reste des mesures à remplir pour la journée. Chaque appareil s’abonne séparément. Sur iPhone ou iPad, ajoute d’abord Praxis à l’écran d’accueil.</p>
        <p className="push-status" aria-live="polite">{available ? status : ''}</p>
      </div>
      {available ? (
        <button type="button" onClick={toggle} disabled={busy || !registration}>
          {subscription ? 'Désactiver sur cet appareil' : 'Activer sur cet appareil'}
        </button>
      ) : <span className="status">Indisponible</span>}
    </section>
  );
}
