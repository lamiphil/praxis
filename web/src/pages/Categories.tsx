import { useState } from 'react';
import type { Category } from '../api';
import { PageState } from '../chrome';
import { CategoryFields, nextColor, useCategories, type Draft } from '../categories';
import { useTitle } from '../hooks';
import { Actions, ManagedList, Sheet, SheetForm } from '../sheet';

function usage(c: Category) {
  const parts = [];
  if (c.habitCount) parts.push(`${c.habitCount} habitude${c.habitCount > 1 ? 's' : ''}`);
  if (c.measurementCount) parts.push(`${c.measurementCount} mesure${c.measurementCount > 1 ? 's' : ''}`);
  return parts.join(' · ') || 'Vide';
}

function CategoryForm({ c, isNew, onSaved }: { c: Category; isNew: boolean; onSaved: () => unknown }) {
  const [draft, setDraft] = useState<Draft>({ name: c.name, emoji: c.emoji, color: c.color });
  const [confirming, setConfirming] = useState(false);
  const used = c.habitCount + c.measurementCount;
  return (
    <SheetForm action="/api/categories" onSaved={onSaved} label={isNew ? 'Nouvelle catégorie' : c.name}>
      {!isNew && <input type="hidden" name="id" value={c.id} />}
      <input type="hidden" name="name" value={draft.name} />
      <input type="hidden" name="emoji" value={draft.emoji} />
      <input type="hidden" name="color" value={draft.color} />
      <div className="sf-grid">
        <div className="sf-field wide"><CategoryFields value={draft} onChange={setDraft} autoFocus={isNew} /></div>
      </div>
      {isNew ? (
        <Actions><button type="submit" className="primary-action wide" disabled={!draft.name.trim()}>Ajouter</button></Actions>
      ) : confirming ? (
        <div className="sf-confirm" role="group" aria-label={`Supprimer ${c.name}`}>
          <p className="sf-confirm-name">Supprimer « {c.name} » ?</p>
          <p className="sf-confirm-impact">
            {used ? `${usage(c)} passeront en « Sans catégorie ». Aucune donnée n’est effacée.` : 'Elle n’est utilisée nulle part.'}
          </p>
          <div className="sf-confirm-actions">
            <button type="button" className="sf-secondary" onClick={() => setConfirming(false)}>Annuler</button>
            <button type="submit" className="sf-danger" data-action="/api/categories/delete" formNoValidate>Supprimer</button>
          </div>
        </div>
      ) : (
        <>
          <Actions><button type="submit" className="primary-action wide" disabled={!draft.name.trim()}>Enregistrer</button></Actions>
          <button type="button" className="sf-danger-trigger" onClick={() => setConfirming(true)}>Supprimer la catégorie</button>
        </>
      )}
    </SheetForm>
  );
}

export function CategoriesPage() {
  useTitle('Catégories');
  const { data, error, reload } = useCategories();
  const [open, setOpen] = useState<{ c: Category; isNew: boolean } | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;
  const saved = async () => { setOpen(null); await reload(); };
  const blank: Category = { id: 0, name: '', emoji: '', color: nextColor(data.categories), position: 0, habitCount: 0, measurementCount: 0 };
  return (
    <>
      <ManagedList
        title="Catégories"
        addLabel="Ajouter une catégorie"
        items={data.categories.map((c) => ({ ...c, name: c.emoji ? `${c.emoji}  ${c.name}` : c.name }))}
        archived={[]}
        meta={(c) => <span className="set-row-sub-inline">{usage(c)}</span>}
        onOpen={(c) => setOpen({ c: data.categories.find((x) => x.id === c.id) ?? c, isNew: false })}
        onAdd={() => setOpen({ c: blank, isNew: true })}
        reorderEndpoint="/api/categories/reorder"
        reload={reload}
        footer={<p className="set-note">Les catégories regroupent habitudes et mesures dans la Journée. Elles ne changent pas le score.</p>}
      />
      <Sheet item={open} onClose={() => setOpen(null)} title={(o) => (o.isNew ? 'Nouvelle catégorie' : o.c.name)} form>
        {(o) => <CategoryForm key={o.isNew ? 'new' : o.c.id} c={o.c} isNew={o.isNew} onSaved={saved} />}
      </Sheet>
    </>
  );
}
