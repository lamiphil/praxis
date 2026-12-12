import { useState, type KeyboardEvent } from 'react';
import { AnimatePresence, motion, useReducedMotion } from 'motion/react';
import { request, type Category } from './api';
import { useResource } from './hooks';
import { EASE_OUT } from './ui';
import { text, useLanguage } from './i18n';

export const COLORS: { key: string; label: string }[] = [
  { key: 'green', label: 'Sauge' },
  { key: 'teal', label: 'Menthe' },
  { key: 'blue', label: 'Bleu' },
  { key: 'violet', label: 'Lavande' },
  { key: 'pink', label: 'Rose' },
  { key: 'red', label: 'Brique' },
  { key: 'orange', label: 'Abricot' },
  { key: 'yellow', label: 'Miel' },
  { key: 'gray', label: 'Gris' },
];

const EMOJIS = ['🌿', '💪', '🫂', '🧠', '💼', '📚', '🎨', '🧘', '❤️', '🎮', '🍷', '😴'];
const ENGLISH_COLORS: Record<string, string> = { green: 'Sage', teal: 'Mint', blue: 'Blue', violet: 'Lavender', pink: 'Pink', red: 'Brick', orange: 'Apricot', yellow: 'Honey', gray: 'Gray' };

export type CategoriesData = { categories: Category[]; colors: string[] };

export function useCategories() {
  return useResource<CategoriesData>('/api/categories');
}

export const UNCATEGORIZED = 'Sans catégorie';

// The emoji, or the first letter on the category color.
export function CatBadge({ c, small }: { c: Pick<Category, 'emoji' | 'name' | 'color'>; small?: boolean }) {
  return (
    <span className={`cat-badge${small ? ' is-small' : ''}`} data-color={c.color} aria-hidden="true">
      {c.emoji || c.name.trim().charAt(0).toUpperCase()}
    </span>
  );
}

export type Group<T> = { category: Category | null; items: T[] };

// Items grouped in category order, uncategorized last; empty groups dropped.
export function groupByCategory<T extends { categoryId: number | null }>(items: T[], categories: Category[]): Group<T>[] {
  const known = new Set(categories.map((c) => c.id));
  const groups: Group<T>[] = categories.map((category) => ({ category, items: items.filter((i) => i.categoryId === category.id) }));
  groups.push({ category: null, items: items.filter((i) => i.categoryId == null || !known.has(i.categoryId)) });
  return groups.filter((g) => g.items.length > 0);
}

export type Draft = { name: string; emoji: string; color: string };

export function nextColor(categories: Category[]) {
  return COLORS[categories.length % (COLORS.length - 1)].key;
}

// Emoji, name and color, controlled. Unnamed inputs, so it can live inside
// another form (the habit sheet) without adding fields to it.
export function CategoryFields({ value, onChange, onEnter, autoFocus }: {
  value: Draft; onChange: (d: Draft) => void; onEnter?: () => void; autoFocus?: boolean;
}) {
  const { language } = useLanguage();
  const enter = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') { e.preventDefault(); onEnter?.(); }
  };
  return (
    <div className="cat-fields">
      <div className="cat-name-row">
        <input
          className="cat-emoji-input"
          value={value.emoji}
          onChange={(e) => onChange({ ...value, emoji: e.target.value })}
          onKeyDown={enter}
          maxLength={16}
          placeholder="🙂"
          aria-label="Emoji"
          data-color={value.color}
        />
        <input
          value={value.name}
          onChange={(e) => onChange({ ...value, name: e.target.value })}
          onKeyDown={enter}
          maxLength={40}
          placeholder="ex. Lifestyle"
          aria-label={text(language, 'Nom de la catégorie', 'Category name')}
          autoFocus={autoFocus}
        />
      </div>
      <div className="cat-emojis" role="group" aria-label={text(language, 'Emoji suggérés', 'Suggested emoji')}>
        {EMOJIS.map((e) => (
          <button key={e} type="button" aria-pressed={value.emoji === e} onClick={() => onChange({ ...value, emoji: value.emoji === e ? '' : e })}>{e}</button>
        ))}
      </div>
      <div className="cat-colors" role="radiogroup" aria-label={text(language, 'Couleur', 'Color')}>
        {COLORS.map((c) => (
          <button
            key={c.key}
            type="button"
            role="radio"
            aria-checked={value.color === c.key}
            aria-label={language === 'en' ? ENGLISH_COLORS[c.key] : c.label}
            title={language === 'en' ? ENGLISH_COLORS[c.key] : c.label}
            data-color={c.key}
            onClick={() => onChange({ ...value, color: c.key })}
          />
        ))}
      </div>
    </div>
  );
}

// One tap to file an item; "+" creates a category in place and selects it.
// Posts as the hidden field category_id of the surrounding form.
export function CategoryPicker({ initial }: { initial: number | null }) {
  const { language } = useLanguage();
  const { data, reload } = useCategories();
  const [selected, setSelected] = useState(initial == null ? '' : String(initial));
  const [creating, setCreating] = useState<Draft | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const reduce = useReducedMotion();
  const categories = data?.categories ?? [];

  const create = async () => {
    if (!creating || busy) return;
    if (!creating.name.trim()) { setError(text(language, 'Donne-lui un nom.', 'Give it a name.')); return; }
    setBusy(true);
    setError('');
    try {
      const body = new URLSearchParams({ name: creating.name, emoji: creating.emoji, color: creating.color });
      const { id } = await (await request('/api/categories', { method: 'POST', body })).json();
      await reload();
      setSelected(String(id));
      setCreating(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="sf-field wide cat-picker">
      <span id="cat-picker-label">{text(language, 'Catégorie', 'Category')}</span>
      <input type="hidden" name="category_id" value={selected} />
      <div className="sf-chips" role="radiogroup" aria-labelledby="cat-picker-label">
        <button type="button" role="radio" aria-checked={selected === ''} onClick={() => setSelected('')}>{text(language, 'Aucune', 'None')}</button>
        {categories.map((c) => (
          <button key={c.id} type="button" role="radio" aria-checked={selected === String(c.id)} data-color={c.color} className="cat-chip" onClick={() => setSelected(String(c.id))}>
            <CatBadge c={c} small />{c.name}
          </button>
        ))}
        {!creating && (
          <button type="button" className="cat-new" onClick={() => setCreating({ name: '', emoji: '', color: nextColor(categories) })}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 6v12M6 12h12" /></svg>{text(language, 'Nouvelle', 'New')}
          </button>
        )}
      </div>
      <AnimatePresence initial={false}>
        {creating && (
          <motion.div
            className="cat-create"
            initial={reduce ? { opacity: 0 } : { opacity: 0, height: 0 }}
            animate={reduce ? { opacity: 1 } : { opacity: 1, height: 'auto' }}
            exit={reduce ? { opacity: 0 } : { opacity: 0, height: 0 }}
            transition={{ duration: 0.22, ease: EASE_OUT }}
          >
            <div className="cat-create-inner">
              <CategoryFields value={creating} onChange={setCreating} onEnter={create} autoFocus />
              {error && <p className="sf-error" role="alert">{error}</p>}
              <div className="cat-create-actions">
                <button type="button" className="sf-secondary" onClick={() => { setCreating(null); setError(''); }}>{text(language, 'Annuler', 'Cancel')}</button>
                <button type="button" className="primary-action" onClick={create} disabled={busy}>{text(language, 'Créer', 'Create')}</button>
              </div>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
