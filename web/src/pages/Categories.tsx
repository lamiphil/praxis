import { useState } from 'react';
import type { Category } from '../api';
import { PageState } from '../chrome';
import { CategoryFields, nextColor, useCategories, type Draft } from '../categories';
import { useTitle } from '../hooks';
import { Actions, ManagedList, Sheet, SheetForm } from '../sheet';
import { text, useLanguage } from '../i18n';

function usage(c: Category, language: 'fr' | 'en') {
  const parts = [];
  if (c.habitCount) parts.push(text(language, `${c.habitCount} habitude${c.habitCount > 1 ? 's' : ''}`, `${c.habitCount} habit${c.habitCount > 1 ? 's' : ''}`));
  if (c.measurementCount) parts.push(text(language, `${c.measurementCount} mesure${c.measurementCount > 1 ? 's' : ''}`, `${c.measurementCount} measurement${c.measurementCount > 1 ? 's' : ''}`));
  return parts.join(' · ') || text(language, 'Vide', 'Empty');
}

function CategoryForm({ c, isNew, onSaved }: { c: Category; isNew: boolean; onSaved: () => unknown }) {
  const { language } = useLanguage();
  const [draft, setDraft] = useState<Draft>({ name: c.name, emoji: c.emoji, color: c.color });
  const [confirming, setConfirming] = useState(false);
  const used = c.habitCount + c.measurementCount;
  return (
    <SheetForm action="/api/categories" onSaved={onSaved} label={isNew ? text(language, 'Nouvelle catégorie', 'New category') : c.name}>
      {!isNew && <input type="hidden" name="id" value={c.id} />}
      <input type="hidden" name="name" value={draft.name} />
      <input type="hidden" name="emoji" value={draft.emoji} />
      <input type="hidden" name="color" value={draft.color} />
      <div className="sf-grid">
        <div className="sf-field wide"><CategoryFields value={draft} onChange={setDraft} autoFocus={isNew} /></div>
      </div>
      {isNew ? (
        <Actions><button type="submit" className="primary-action wide" disabled={!draft.name.trim()}>{text(language, 'Ajouter', 'Add')}</button></Actions>
      ) : confirming ? (
        <div className="sf-confirm" role="group" aria-label={`${text(language, 'Supprimer', 'Delete')} ${c.name}`}>
          <p className="sf-confirm-name">{text(language, `Supprimer « ${c.name} » ?`, `Delete “${c.name}”?`)}</p>
          <p className="sf-confirm-impact">
            {used ? text(language, `${usage(c, language)} passeront en « Sans catégorie ». Aucune donnée n’est effacée.`, `${usage(c, language)} will become “Uncategorized”. No data is deleted.`) : text(language, 'Elle n’est utilisée nulle part.', 'It is not used anywhere.')}
          </p>
          <div className="sf-confirm-actions">
            <button type="button" className="sf-secondary" onClick={() => setConfirming(false)}>{text(language, 'Annuler', 'Cancel')}</button>
            <button type="submit" className="sf-danger" data-action="/api/categories/delete" formNoValidate>{text(language, 'Supprimer', 'Delete')}</button>
          </div>
        </div>
      ) : (
        <>
          <Actions><button type="submit" className="primary-action wide" disabled={!draft.name.trim()}>{text(language, 'Enregistrer', 'Save')}</button></Actions>
          <button type="button" className="sf-danger-trigger" onClick={() => setConfirming(true)}>{text(language, 'Supprimer la catégorie', 'Delete category')}</button>
        </>
      )}
    </SheetForm>
  );
}

export function CategoriesPage() {
  const { language } = useLanguage();
  useTitle(text(language, 'Catégories', 'Categories'));
  const { data, error, reload } = useCategories();
  const [open, setOpen] = useState<{ c: Category; isNew: boolean } | null>(null);
  if (!data) return <PageState error={error} narrow={false} />;
  const saved = async () => { setOpen(null); await reload(); };
  const blank: Category = { id: 0, name: '', emoji: '', color: nextColor(data.categories), position: 0, habitCount: 0, measurementCount: 0 };
  return (
    <>
      <ManagedList
        title={text(language, 'Catégories', 'Categories')}
        addLabel={text(language, 'Ajouter une catégorie', 'Add category')}
        items={data.categories.map((c) => ({ ...c, name: c.emoji ? `${c.emoji}  ${c.name}` : c.name }))}
        archived={[]}
        meta={(c) => <span className="set-row-sub-inline">{usage(c, language)}</span>}
        onOpen={(c) => setOpen({ c: data.categories.find((x) => x.id === c.id) ?? c, isNew: false })}
        onAdd={() => setOpen({ c: blank, isNew: true })}
        reorderEndpoint="/api/categories/reorder"
        reload={reload}
        footer={<p className="set-note">{text(language, 'Les catégories regroupent habitudes et mesures dans la Journée. Elles ne changent pas le score.', 'Categories group habits and measurements on Day. They do not change the score.')}</p>}
      />
      <Sheet item={open} onClose={() => setOpen(null)} title={(o) => (o.isNew ? text(language, 'Nouvelle catégorie', 'New category') : o.c.name)} form>
        {(o) => <CategoryForm key={o.isNew ? 'new' : o.c.id} c={o.c} isNew={o.isNew} onSaved={saved} />}
      </Sheet>
    </>
  );
}
