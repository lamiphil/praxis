# Praxis — agent instructions

## Design system (v2)

Every new feature, screen, sheet or component follows the Praxis design system v2.
Do not invent one-off colors, radii, font sizes or component styles.

- Reference: the approved design-system artifact (`.pi/artifacts/praxis-design-system/` in the perso workspace) and the Objectives screen (`web/src/pages/Objectives.tsx`), which is the reference implementation.
- Tokens: `static/style.css` (`:root` light and dark blocks). Use the variables: `--bg`, `--surface`, `--surface-2`, `--surface-3`, `--line`, `--line-strong`, `--text`, `--muted`, `--faint`, `--accent`, `--accent-ink`, `--accent-soft`, `--warm`, `--danger`, `--blue`, `--violet` and their `-soft` tints, `--radius-*`, `--t-fast` / `--t` / `--t-slow`, `--ease-out`.
- Components: `web/src/system.css`, all prefixed `ds-`. Reuse them before writing new CSS: `ds-head` + `ds-eyebrow` + `ds-title`, `ds-section`, `ds-card` (`is-glow`), `ds-row`, `ds-tile`, `ds-dot`, `ds-pill` (`data-status`), `ds-track` (`data-p` / `data-e`), `ds-score` / `ds-score-card`, `ds-stat`, `ds-seg`, `ds-field`, `ds-preview`, `ds-note`, `ds-banner`, `ds-empty`, `ds-btn*`, `ds-icon-btn`, `ds-story`.
- New shared components go in `system.css` with the `ds-` prefix. Screen-only layout goes in `app.css` under a short screen prefix.
- Both light and dark mode must look right. Check both before showing screenshots.

Rules:

- Surfaces are layered (`bg` → `surface` → `surface-2` → `surface-3`) with translucent hairlines, not solid borders or heavy shadows.
- Section labels are 12px uppercase tracked micro-labels. 12px is the minimum text size.
- Newsreader serif for titles and numbers you read (scores, stats, page titles). Sans 650 with tabular numerals for numbers you type (steppers, measure inputs).
- Segmented controls for exclusive choices; chips only for multi-select.
- Status: accent for good, `warm` for at risk, `danger` only for missed or destructive. Never red for "behind".
- Scales keep the approved selected-only red–amber–green tint.
- The CSP is `style-src 'self'`: no inline styles. Drive widths and colors through `data-*` attributes (`data-p`, `data-color`, `data-score`).
- Motion uses the token easing and durations and respects `prefers-reduced-motion`.
- Every user-facing string goes through `text(language, fr, en)`.

## Workflow

- Show phone-sized (390×844) Playwright screenshots in light and dark to the user before tagging a release.
- Releases that change the schema need a manual R2 backup job first.
- Bump the version in the Settings footer with each release.
- Never include foreign `_log.md` edits in a commit.
