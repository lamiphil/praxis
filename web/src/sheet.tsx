import { useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { Drawer } from '@base-ui/react/drawer';
import { postForm } from './api';
import { BackLink, Chevron } from './chrome';
import { SortableList } from './forms';

// Bottom sheet shared by Journée and the settings pages. It keeps the last
// content while it slides out.
export function Sheet<T>({ item, onClose, title, form, children }: {
  item: T | null; onClose: () => void; title: (item: T) => string; form?: boolean;
  children: (item: T) => ReactNode;
}) {
  const [shown, setShown] = useState<T | null>(item);
  useEffect(() => { if (item !== null) setShown(item); }, [item]);
  const current = item ?? shown;
  return (
    <Drawer.Root open={item !== null} onOpenChange={(open) => { if (!open) onClose(); }}>
      <Drawer.Portal>
        <Drawer.Backdrop className="px-sheet-backdrop" />
        <Drawer.Viewport className="px-sheet-viewport">
          <Drawer.Popup className={`px-sheet${form ? ' is-form' : ''}`}>
            <span className="px-sheet-grip" aria-hidden="true" />
            {current !== null && (
              <>
                <Drawer.Title className="px-sheet-title">{title(current)}</Drawer.Title>
                {children(current)}
              </>
            )}
          </Drawer.Popup>
        </Drawer.Viewport>
      </Drawer.Portal>
    </Drawer.Root>
  );
}

// A form posted with fetch. The clicked button may post elsewhere
// (data-action) or override one field (data-field / data-value; an empty
// value removes the field).
export function SheetForm({ action, onSaved, children, label }: {
  action: string; onSaved: () => unknown; children: ReactNode; label: string;
}) {
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const submitter = (event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null;
    const params = new URLSearchParams();
    new FormData(event.currentTarget).forEach((value, key) => params.append(key, String(value)));
    const { field, value } = submitter?.dataset ?? {};
    if (field) {
      if (value) params.set(field, value); else params.delete(field);
    }
    setBusy(true);
    setError('');
    try {
      await postForm(submitter?.dataset.action ?? action, params);
      await onSaved();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="sf" onSubmit={onSubmit} aria-busy={busy} aria-label={label}>
      {children}
      {error && <p className="sf-error" role="alert">{error}</p>}
    </form>
  );
}

export function Field({ label, children, wide }: { label: string; children: ReactNode; wide?: boolean }) {
  return <label className={`sf-field${wide ? ' wide' : ''}`}><span>{label}</span>{children}</label>;
}

export function More({ children, open }: { children: ReactNode; open?: boolean }) {
  // The drawer's swipe handler captures the pointer on anything that is not a
  // button, so a mouse click never reached the <summary>. role="button" puts it
  // on the drawer's ignore list. Closed fields are still submitted.
  const [shown, setShown] = useState(open ?? false);
  return (
    <details className="sf-more" open={shown}>
      <summary
        role="button"
        aria-expanded={shown}
        onClick={(event) => { event.preventDefault(); setShown((v) => !v); }}
      >Plus d’options<Chevron /></summary>
      <div className="sf-grid">{children}</div>
    </details>
  );
}

export function Actions({ children }: { children: ReactNode }) {
  return <div className="sf-actions">{children}</div>;
}

// Two-step "Supprimer définitivement" that lives inside a SheetForm.
// Closed: renders the regular actions and a small danger trigger below them.
// Confirming: hides the regular actions, shows a warning panel with the
// count of values that will be erased and a timed submit button that posts
// to `action` through the parent form. 2 s delay before the button arms,
// so a stray tap on the sheet never deletes anything.
export function DangerDelete({ action, name, valueCount, blockedBy, children }: {
  action: string; name: string; valueCount: number; blockedBy?: string | null; children: ReactNode;
}) {
  const [confirming, setConfirming] = useState(false);
  const [ready, setReady] = useState(false);
  useEffect(() => {
    if (!confirming) { setReady(false); return; }
    const timer = window.setTimeout(() => setReady(true), 2000);
    return () => window.clearTimeout(timer);
  }, [confirming]);
  if (!confirming) {
    return (<>
      <div className="sf-actions">{children}</div>
      <button type="button" className="sf-danger-trigger" onClick={() => setConfirming(true)}>
        Supprimer définitivement
      </button>
    </>);
  }
  const impact = valueCount === 0
    ? 'Aucune donnée enregistrée.'
    : `${valueCount} jour${valueCount > 1 ? 's' : ''} enregistré${valueCount > 1 ? 's' : ''} seront effacés.`;
  return (
    <div className="sf-confirm" role="group" aria-label={`Supprimer ${name}`}>
      <p className="sf-confirm-name">Supprimer « {name} » définitivement ?</p>
      <p className="sf-confirm-impact">{impact}</p>
      {blockedBy
        ? <p className="sf-confirm-warn">L’habitude « {blockedBy} » la coche : délie-la avant de supprimer.</p>
        : <p className="sf-confirm-warn">Action irréversible. Les sauvegardes R2 et l’export CSV restent disponibles.</p>}
      <div className="sf-confirm-actions">
        <button type="button" className="sf-secondary" onClick={() => setConfirming(false)}>Annuler</button>
        <button
          type="submit"
          className="sf-danger"
          data-action={action}
          formNoValidate
          disabled={!ready || !!blockedBy}
          aria-disabled={!ready || !!blockedBy}
        >
          Supprimer définitivement
        </button>
      </div>
    </div>
  );
}

type Item = { id: number; name: string };

// A settings list: one row per item (tap to edit), archived items folded
// away, and an explicit reorder mode so the handles stay out of the way.
export function ManagedList<T extends Item>({ title, addLabel, items, archived, meta, onOpen, onAdd, reorderEndpoint, reload, footer }: {
  title: string; addLabel: string; items: T[]; archived: T[];
  meta: (item: T) => ReactNode; onOpen: (item: T) => void; onAdd: () => void;
  reorderEndpoint: string; reload: () => unknown; footer?: ReactNode;
}) {
  const [sorting, setSorting] = useState(false);
  const row = (item: T) => (
    <button key={item.id} type="button" className="set-row" onClick={() => onOpen(item)}>
      <span className="set-row-name">{item.name}</span>
      <span className="set-row-meta">{meta(item)}</span>
      <Chevron />
    </button>
  );
  return (
    <main id="main" className="set-page">
      <BackLink />
      <div className="set-head">
        <h1>{title}</h1>
        {!sorting && (
          <button type="button" className="set-add" aria-label={addLabel} onClick={onAdd}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 6v12M6 12h12" /></svg>
          </button>
        )}
      </div>

      {items.length === 0 && <p className="set-empty">Rien pour le moment. Touche + pour commencer.</p>}
      {sorting ? (
        <SortableList items={items} tail={archived.map((item) => item.id)} endpoint={reorderEndpoint} onSaved={reload}>
          {(item, handle) => (
            <div className="set-row is-sorting">
              <span className="set-row-name">{item.name}</span>
              {handle}
            </div>
          )}
        </SortableList>
      ) : items.length > 0 && <div className="px-list">{items.map(row)}</div>}

      {items.length > 1 && (
        <button type="button" className="set-link" onClick={() => setSorting(!sorting)}>
          {sorting ? 'Terminé' : 'Réorganiser'}
        </button>
      )}

      {!sorting && archived.length > 0 && (
        <details className="set-archived">
          <summary>Archivées · {archived.length}<Chevron /></summary>
          <div className="px-list">{archived.map(row)}</div>
        </details>
      )}
      {!sorting && footer}
    </main>
  );
}
