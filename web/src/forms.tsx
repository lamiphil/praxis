import { useEffect, useState, type ReactNode } from 'react';
import { Reorder, useDragControls, type DragControls } from 'motion/react';
import { postForm } from './api';
import { text, useLanguage } from './i18n';

type Status = { kind: 'idle' | 'saving' | 'saved' | 'error'; message: string };

function useStatus() {
  const [status, setStatus] = useState<Status>({ kind: 'idle', message: '' });
  useEffect(() => {
    if (status.kind !== 'saved') return;
    const timer = setTimeout(() => setStatus({ kind: 'idle', message: '' }), 2500);
    return () => clearTimeout(timer);
  }, [status]);
  return [status, setStatus] as const;
}

export function StatusText({ status }: { status: Status }) {
  const { language } = useLanguage();
  return (
    <p className="form-status" data-kind={status.kind} role={status.kind === 'error' ? 'alert' : 'status'} aria-live="polite">
      {status.kind === 'saving' ? text(language, 'Enregistrement…', 'Saving…') : status.message}
    </p>
  );
}

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

type Item = { id: number; name: string };

// Drag-and-drop list: drag the handle (or use the arrow keys on it); the new
// order is saved as soon as the item is dropped.
export function SortableList<T extends Item>({ items, tail = [], endpoint, onSaved, children }: {
  items: T[]; tail?: number[]; endpoint: string; onSaved: () => unknown;
  children: (item: T, handle: ReactNode) => ReactNode;
}) {
  const { language } = useLanguage();
  const serverOrder = items.map((item) => item.id).join(',');
  const [order, setOrder] = useState(() => items.map((item) => item.id));
  const [status, setStatus] = useStatus();
  useEffect(() => { setOrder(serverOrder ? serverOrder.split(',').map(Number) : []); }, [serverOrder]);

  const save = async (next: number[]) => {
    if (next.join(',') === serverOrder) return;
    setStatus({ kind: 'saving', message: '' });
    try {
      await postForm(endpoint, new URLSearchParams({ order: [...next, ...tail].join(',') }));
      setStatus({ kind: 'saved', message: text(language, 'Ordre enregistré', 'Order saved') });
      await onSaved();
    } catch (e) {
      setStatus({ kind: 'error', message: message(e) });
      setOrder(serverOrder.split(',').map(Number));
    }
  };
  const move = (id: number, delta: number) => {
    const index = order.indexOf(id);
    const target = index + delta;
    if (target < 0 || target >= order.length) return;
    const next = order.slice();
    [next[index], next[target]] = [next[target], next[index]];
    setOrder(next);
    save(next);
  };
  const byId = new Map(items.map((item) => [item.id, item]));
  return (
    <>
      <StatusText status={status} />
      <Reorder.Group as="div" axis="y" values={order} onReorder={setOrder} className="px-list sort-list">
        {order.map((id) => {
          const item = byId.get(id);
          return item ? (
            <SortableItem key={id} id={id} onDrop={() => save(order)}>
              {(controls) => children(item, <Handle name={item.name} controls={controls} onMove={(delta) => move(id, delta)} />)}
            </SortableItem>
          ) : null;
        })}
      </Reorder.Group>
    </>
  );
}

function SortableItem({ id, onDrop, children }: { id: number; onDrop: () => void; children: (controls: DragControls) => ReactNode }) {
  const controls = useDragControls();
  return (
    <Reorder.Item
      as="div"
      value={id}
      className="sortable-item"
      dragListener={false}
      dragControls={controls}
      onDragEnd={onDrop}
      whileDrag={{ scale: 1.02, boxShadow: 'var(--shadow-md)', zIndex: 2 }}
    >
      {children(controls)}
    </Reorder.Item>
  );
}

function Handle({ name, controls, onMove }: { name: string; controls: DragControls; onMove: (delta: number) => void }) {
  const { language } = useLanguage();
  return (
    <button
      className="drag-handle"
      type="button"
      aria-label={text(language, `Déplacer ${name} (flèches haut et bas)`, `Move ${name} (up and down arrows)`)}
      title={text(language, 'Glisser pour déplacer', 'Drag to move')}
      onPointerDown={(event) => controls.start(event)}
      onKeyDown={(event) => {
        if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
          event.preventDefault();
          onMove(event.key === 'ArrowUp' ? -1 : 1);
        }
      }}
    >
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 9h14M5 15h14" /></svg>
    </button>
  );
}
