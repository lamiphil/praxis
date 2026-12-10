import { useEffect, useState, type FormEvent, type ReactNode } from 'react';
import { Reorder, useDragControls, type DragControls } from 'motion/react';
import { postForm } from './api';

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
  return (
    <p className="form-status" data-kind={status.kind} role={status.kind === 'error' ? 'alert' : 'status'} aria-live="polite">
      {status.kind === 'saving' ? 'Enregistrement…' : status.message}
    </p>
  );
}

const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

// A form posted with fetch. A submit button can point elsewhere with
// data-action (archive, delete…) and set its own confirmation text with data-done.
export function ApiForm({ action, className, onDone, reset, children, ...rest }: {
  action: string; className?: string; onDone: () => unknown; reset?: boolean; children: ReactNode;
  'aria-label'?: string;
}) {
  const [status, setStatus] = useStatus();
  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = event.currentTarget;
    const submitter = (event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null;
    const params = new URLSearchParams();
    new FormData(form).forEach((value, key) => params.append(key, String(value)));
    setStatus({ kind: 'saving', message: '' });
    try {
      await postForm(submitter?.dataset.action ?? action, params);
      if (reset) form.reset();
      setStatus({ kind: 'saved', message: submitter?.dataset.done ?? 'Enregistré' });
      await onDone();
    } catch (e) {
      setStatus({ kind: 'error', message: message(e) });
    }
  };
  return (
    <form className={className} onSubmit={onSubmit} aria-busy={status.kind === 'saving'} {...rest}>
      {children}
      <StatusText status={status} />
    </form>
  );
}

type Item = { id: number; name: string };

// Drag-and-drop list: drag the handle (or use the arrow keys on it); the new
// order is saved as soon as the item is dropped.
export function SortableList<T extends Item>({ items, endpoint, onSaved, children }: {
  items: T[]; endpoint: string; onSaved: () => unknown;
  children: (item: T, handle: ReactNode) => ReactNode;
}) {
  const serverOrder = items.map((item) => item.id).join(',');
  const [order, setOrder] = useState(() => items.map((item) => item.id));
  const [status, setStatus] = useStatus();
  useEffect(() => { setOrder(serverOrder ? serverOrder.split(',').map(Number) : []); }, [serverOrder]);

  const save = async (next: number[]) => {
    if (next.join(',') === serverOrder) return;
    setStatus({ kind: 'saving', message: '' });
    try {
      await postForm(endpoint, new URLSearchParams({ order: next.join(',') }));
      setStatus({ kind: 'saved', message: 'Ordre enregistré' });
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
      <Reorder.Group as="div" axis="y" values={order} onReorder={setOrder} className="settings-list">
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
      whileDrag={{ scale: 1.01, boxShadow: 'var(--shadow-md)' }}
    >
      {children(controls)}
    </Reorder.Item>
  );
}

function Handle({ name, controls, onMove }: { name: string; controls: DragControls; onMove: (delta: number) => void }) {
  return (
    <button
      className="drag-handle"
      type="button"
      aria-label={`Déplacer ${name} (flèches haut et bas)`}
      title="Glisser pour déplacer"
      onPointerDown={(event) => controls.start(event)}
      onKeyDown={(event) => {
        if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
          event.preventDefault();
          onMove(event.key === 'ArrowUp' ? -1 : 1);
        }
      }}
    >
      ⠿
    </button>
  );
}
