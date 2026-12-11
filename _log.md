# Praxis - Log

## 2026-12-11 - Permanent delete for archived settings items

**2026-12-11 | 15:04**

Philippe can now erase an archived habit, mesure or échelle together with all its recorded values.

- Store: `DeleteHabit` (requires archived) and `PurgeMeasurement` (requires archived; refuses while a habit still derives from the measurement, naming it so Philippe knows what to unlink). Both run in one transaction; `Habit.ValueCount` and `DerivedByNames()` feed the UI.
- API: `POST /api/habits/delete`, `POST /api/measurements/purge` and `POST /api/scales/purge`. The existing “Supprimer” empty-delete stays as is.
- UI: shared `DangerDelete` in `sheet.tsx`. In the archived item’s sheet, tapping “Supprimer définitivement” opens a two-step panel showing the item name, the count of days that will be erased, and a 2-second-disabled red confirmation button. A measurement linked by a habit keeps the button disabled with a clear message. No `note-journee` special case; the only safety is the confirmation panel.
- Tests: store covers archived delete erasing values, active delete rejected, unknown ids, purge rejected while active, archived purge erasing values, derived-link block + `DerivedByNames` output. Playwright phone smoke on a local image verified archive → confirm → 2 s wait → delete through `/api/habits/delete`.

### Next step

- Tag `v0.9.1` and bump the homelab deployment image; take an R2 backup first.

## 2026-12-11 - New app at the real URLs (v0.9.0)

**2026-12-11 | 14:07**

Full cutover to the React app, released as `v0.9.0`.

- `/day`, `/calendar`, `/trends`, `/settings`, `/habits`, `/measurements` and `/scales` now serve the app shell. `/` still redirects to `/day`, so the PWA start URL and the reminder links keep working. `/app/...` links from the preview get a 301 to the same page without the prefix.
- The old Go templates and their form routes are gone (`POST /day`, `/habits…`, `/measurements…`, `/scales…`), along with `day.js`, `reorder.js`, `trends.js`, `push.js` and SortableJS. Saves go only through `/api/…`. Login, logout, CSV exports and push subscribe stay server-side.
- Template-only fields and helpers were removed (`htmlForm`, trend hrefs, `DoneCount`, `DerivedOpLabel`).
- Tests: the HTML route tests now check the app shell, the login redirect, the `/app/` redirect and the same data through the JSON API. Playwright suites pass on the real URLs (rating 9, pages 33, entry 24, desktop 13, options 6, touch swipe ok); the only failure is the known mouse-drag swipe in phone emulation.
- Includes the day rating migration (drops `days.rating`). Rollback to `0.8.4` needs the R2 backup taken before the deploy.

**2026-12-11 | 14:48**

Released and deployed `v0.9.0`; the live migration kept every day rating.

- Fast-forwarded `main` to the SPA branch, pushed it and tagged `v0.9.0`. The GHCR image workflow passed.
- Took a manual R2 backup before the homelab image bump.
- Checked live: `days.rating` is gone, 40 `note-journee` values remain, the marker `rating_as_scale` is set, `/day` serves the app and `/static/day.js` returns 404.
- Moved the unsaved `v0.8.3` log entries from the main worktree into this log.

### Next step

- Check the installed PWA on a real phone after its first reload.

## 2026-12-11 - Day rating becomes an ordinary scale

**2026-12-11 | 13:55**

Philippe wanted "Ta journée" to be a scale like any other, in the backend and the database too.

- Database (one-time migration, marker `rating_as_scale`): every `days.rating` value is copied into the `note-journee` scale, which is renamed "Ta journée" and moved first. Then `days` is rebuilt without the `rating` column and its CHECK (foreign keys off during the rebuild, `foreign_key_check` after). On a copy of the live DB: 39 ratings kept, and the days, habit values and measurement values counts are unchanged. Running it again does nothing.
- Backend: the system-measurement concept is gone (no hidden rows, no edit/delete/link block). `SaveDay` lost its rating argument and the form field `rating`, and the rating mirror, `RatingTrend`, the dedicated trend series and the `note` CSV column were removed. The day rating now goes through the generic measurement path: Journée, Tendances, CSV and the 20 h reminder see it like any other scale.
- Calendar: "Notée / Sans note" becomes "Complète / Échelles incomplètes". A saved day is complete when every non-archived scale created on or before that day has a value.
- SPA: Ressenti lists all scales in position order with the same card. Tendances has no special rating card. Échelles lists "Ta journée" as a normal row.
- The old HTML pages were updated to match (no rating fieldset, no system section, `trends.js?v=5`).
- Rollback: 0.8.4 reads `days.rating` and cannot start on a migrated DB without it, so a rollback needs the pre-deploy R2 backup.
- Before deploy: the Grafana `Praxis — Habitudes` trend query uses `COALESCE(<note-journee>, d.rating)` and must drop `d.rating`.
- Tests: Go tests updated (new: rating as ordinary scale, complete/partial statuses, migration drops the column). New Playwright `rating-test.mjs` (9 passes); the other suites still pass.

## 2026-12-11 - React SPA: scales picked in one tap

**2026-12-11 | 13:10**

Philippe found that opening a sheet to rate Productivité was one step too many. Each scale in Ressenti now shows its buttons directly under "Ta journée", with the same size and a "–" to clear. The scale sheet is gone; the sheet now only opens for numeric measures. Playwright suites updated and passing.

## 2026-12-11 - React SPA: type a measure value

**2026-12-11 | 12:37**

Philippe wanted to type a value as well as use −/+.

- The number between − and + (and the big number in the measure sheet) is now a button. Tapping or clicking it turns it into a decimal field (`inputMode=decimal`, so phones show the number pad). Enter or leaving the field keeps the value, Escape cancels.
- A comma works. The value is clamped to the measure bounds and snapped to its step, since the server rejects anything else (6,8 h becomes 6,75). Text that is not a number is ignored. An empty field clears the value, and the server then saves the default if the measure has one.
- Also fixed "Plus d'options" in the settings sheets: the drawer's swipe handler captured clicks on the `<summary>`, so it never opened. It now has role=button, which the drawer ignores.
- Tests: new Playwright entry check on phone and computer (24 passes); the other suites still pass.

## 2026-12-11 - React SPA: computer layout

**2026-12-11 | 12:06**

Philippe also uses Praxis from a computer and wanted it to fit there, with the phone version left exactly as it is. All new rules apply only to wide screens or a mouse.

- Journée (from 1024px): two columns, with habits on the left and Mesures plus Ressenti on the right.
- Tendances (from 1024px): "Ta journée" spans the full width, and the other charts sit two per row.
- Sheets (from 760px): they open as centered dialogs with a fade and scale instead of sliding up. Escape or a click outside closes them.
- Keyboard: ← and → change the day on Journée and the month on Calendrier. They are ignored in text fields, in the 1–13 buttons, and while a sheet is open.
- Mouse: rows get hover states. Swipe-to-navigate is off with a mouse or trackpad because it fought text selection. Touch swipe is unchanged.
- Tests: new desktop Playwright check (13 passes). The phone suites still pass, including the real touch swipe.

## 2026-12-10 - React SPA: simpler settings, Ressenti on Journée

**2026-12-11 | 11:05**

Philippe found the settings pages too dense and the Productivité scale breaking the −/+ rows. Decisions (one question each, recommended option chosen every time): scales grouped with the day rating, list + edit sheet for settings, value presets for scales, explicit reorder mode.

- Journée: Mesures holds only −/+ rows. A new "Ressenti" section leads with "Ta journée" (large 1–13 buttons) and lists the other scales as compact rows; tapping one opens a sheet, and picking a value closes it.
- Habitudes, Mesures, Échelles: one line per item with a short summary (goal like `7–9 h`, `Fibonacci`, an `Auto` tag for derived habits). Tap a row or + to edit in a bottom sheet with the basic fields; rare fields sit under "Plus d'options". Archived items fold into "Archivées · n". Drag handles only appear after "Réorganiser". Échelles values come from presets (Fibonacci, 1 à 5, 1 à 10) or "Personnalisée", with a live preview; the range generator is gone from the UI (the server still accepts it). Long help texts are gone.
- Réglages: plain rows, the 20 h reminder is a switch, CSV exports only live here now.
- Tendances: one card per measure (average, days recorded, goal, chart) instead of summary cards plus chart cards; a segmented 7/30/90 control; the archived toggle moved to the bottom.
- Fixed a live bug: reordering Mesures or Échelles always failed with "order is incomplete" once the other kind existed, since the store wanted every measurement id. `ReorderMeasurements` now swaps the given rows among the positions they already hold.
- Tests: Go store test for subset reorder; Playwright 34 checks on a copy of the live data, no console errors.

## 2026-12-10 - React SPA revamp: all pages

**2026-12-10 | 16:42**

Calendrier, Tendances, Réglages, Habitudes, Mesures and Échelles now run in the React app under `/app/`, next to Journée. The HTML pages and their form handlers stay as the rollback path until the cutover.

- Go: every POST handler for habits, measurements and scales is now a `formAction` (`func(*http.Request) error`), wrapped by `htmlForm` (400 text / 303 back) for the HTML pages and `apiForm` (JSON 400 / 204) for `/api/...`. GET pages split into `buildCalendar`, `buildTrends`, `buildHabits`, `buildMeasurements`, `buildScales`, served as JSON at `/api/calendar|trends|settings|habits|measurements|scales`. View structs got camelCase JSON tags; templates are unchanged. The duplicate `deleteScale`/`reorderScales` handlers are gone (Mesures and Échelles share one table).
- Web: in-app links everywhere (one page load for a whole session), Calendrier swipes between months, Tendances charts are the `trends.js` drawing ported to React SVG with a ResizeObserver, settings forms post with fetch and show an inline status or the server error. Reordering uses motion `Reorder` with a drag handle and arrow keys, and saves as soon as an item is dropped (no "Enregistrer l’ordre" button).
- Fixed on the way: the Tendances "Voir les valeurs exactes" table had a Note column header but no Note cells, so every column after it was shifted.
- CSP: motion's `AnimatePresence mode="popLayout"` injects a `<style>` tag, so it is not used.
- Tests: Go API tests (calendar, trends, settings, habit create/reorder/archive, measurement and scale create/delete, JSON 400s, HTML redirect kept). Playwright on a copy of the live data: 23 checks across all pages (in-place navigation, month swipe, range switch, create/edit/archive/reactivate, keyboard and touch reorder, server error display, Back, no console errors).
- Next: cutover (app on the real URLs, HTML pages removed), then release.

## 2026-12-10 - React SPA revamp: Journée

**2026-12-10 | 14:07**

Path B (React/Vite SPA embedded in Go) was chosen over Go templates for UI revamp #2. Plan: one big release once every page is migrated; the HTML pages and their form handlers stay until then as the rollback path.

- Go: `api.go` adds `GET /api/day` (day, visible habits, measurements as server-formatted strings, Monday–Sunday week with saved flags) and `POST /api/day` (same form fields as `POST /day`, answers 204). API routes answer 401 instead of redirecting, so the app can tell an expired session from a saved form. `GET /app/` serves `static/app/index.html` for every app route. `buildDayPage` and `saveDayForm` are now shared by the HTML and JSON handlers.
- Web (`web/`): React 19, Vite 8, Base UI 1.9 (Drawer, `CSPProvider disableStyleElements`), motion 15; a small history router where the URL owns the date. Vaul and NumberFlow were dropped: both inject `<style>` tags that the CSP blocks.
- Docker: a `node:24-alpine` stage type-checks and builds the app into `static/app`; the final image stays distroless.
- Tests: Go API tests (401 without session, load, save, invalid date/rating/habit). Playwright on a copy of the live data: autosave, flush of a pending change before a day change, URL and Back navigation, touch swipe, in-app tab link, 401 → `/login`, no console errors.
- Next: Calendrier, Tendances, Réglages and the settings pages; then move the app to the real URLs and remove the HTML pages.

## 2026-12-10 - "Aujourd'hui" pill on the day page (v0.8.3)

**2026-12-10 | 11:32**

Added a soft "Aujourd'hui" pill under the date title on `/day` so a past day can jump back to today without using the arrows.

- Prototyped four variants behind a throwaway `?variant=A|B|C|D` switch (pill under date, round icon button in the header, floating chip above the save bar, text link under the header) and compared them with Playwright screenshots on iPhone 13 and desktop. Kept the pill: clearest tie to the date, no new icon vocabulary, no overlap with the sticky save button.
- Final markup is one anchor inside `.date-picker`, rendered only when `.Day.Date != .Today`: `<a class="today-pill" href="/day">`. No JS, CSP-safe, works without cookies.
- Styling uses `--accent-soft` / `--accent-ink`, `min-height: 32px`, 14 px back-arrow SVG, `position: relative; z-index: 2` so the pill sits above the `.date-input` overlay and catches the tap. Focus-visible outline uses `--accent`.
- Tests: `go vet` and `go test ./... -count=1` pass. Playwright acceptance (iPhone 13) checks the pill is absent on today, present on a past day with text `Aujourd'hui` and `href=/day`, and that clicking it lands back on today with the pill gone.
- Released as `v0.8.3`, published to GHCR via the existing workflow.

**2026-12-10 | 11:50**

Scouted agent skills for a second UI revamp and compared two stack paths.

- Searched the skills.sh registry and the aiforui.dev and jakub.kr catalogs. The shortlist covers visual design (frontend-design, impeccable), design system, components (shadcn, Tailwind 4, Vite, React), htmx, motion, charts and review/QA.
- Compared path (a), Go templates with modern CSS/htmx, against path (b), a React/Vite SPA built in a Docker stage and embedded in the Go binary. Path (b) costs a JSON API, the no-JS fallback, service-worker caching changes, new tests and a larger JS bundle. The strict CSP and the origin check can stay.
- Decision: install no new skills. Activate the already installed pick-ui-library, prototype, variant, state-machine, break, interface-review, ask-emil and learn-taste.
- Decision: prototype the Journée screen on both paths before choosing. No code changed.

### Next step

- Prototype Journée on both paths in a separate worktree, then compare on a phone.

## 2026-12-08 - Habitudes dérivées d'une mesure (v0.8.0)

**2026-12-08 | 11:30**

Une habitude peut maintenant être liée à une mesure numérique avec un opérateur (`<`, `<=`, `>`, `>=`, `==`) et un seuil. L'habitude disparaît alors de la Journée; sa colonne `done` est calculée côté serveur dans `SaveDay` à partir de la valeur de la mesure pour la date. Une case à cocher `habit` postée pour une habitude liée est ignorée (défense en profondeur).

- Migrations additives : `habits.derived_measurement_id|op|threshold` et `measurements.default_value`. Toutes NULL sur les lignes existantes, donc l'ancien comportement est préservé jusqu'à ce qu'un lien soit créé.
- Valeur par défaut d'une mesure numérique : rendue comme `placeholder` sur l'input de Journée et écrite dans `measurement_values` quand le champ est laissé vide à l'enregistrement. Une mesure doit avoir une valeur par défaut pour être liable, ce qui garantit que l'habitude dérivée voit toujours une valeur déterminée.
- Formulaires : `Habitudes` gagne un `<details>` « Lier à une mesure » par habitude (select mesure + op + seuil). `Mesures` gagne un champ `Valeur par défaut`. Les échelles rejettent une valeur par défaut (hors scope pour l'instant).
- `Day.Habits` conserve toutes les habitudes actives; `dayPage.VisibleHabits()` filtre les dérivées côté vue; `DoneCount` compte sur l'ensemble visible. Pas d'impact CSV (l'`export.csv` conserve ses colonnes).
- Validation `SaveHabit` : tous les champs dérivés présents ou tous absents; op dans l'ensemble autorisé; mesure numérique, non archivée, non système, avec valeur par défaut.
- Tests `go test` : aller-retour de `default_value`, défaut hors bornes rejeté, blanc stocke le défaut, blanc sans défaut nettoie, validation dérivée (partielle / op invalide / sans défaut / scale / système), case postée ignorée, les cinq opérateurs. Playwright phone-viewport : création mesure → lien d'habitude → habitude cachée sur Journée → placeholder `0` → save → CSV marque l'habitude réussie.
- Rollback : épingler `0.7.2`. Les colonnes dérivées sont ignorées et `default_value` cesse d'être lue, donc un champ vide redevient « inconnu ». Les données écrites par `0.8.0` restent lisibles.

## 2026-12-02 - Message d'erreur explicite sur /scales (v0.7.2)

**2026-12-02 | 11:25**

Lecture de l'écran : avec seulement `Nom`, `Aide` et `Objectif min` remplis, l'ajout d'une échelle retournait `minimum invalide`. La cause : le placeholder « 1, 2, 3, 5, 8, 13 » du champ `Valeurs` se lit comme une valeur par défaut en mode sombre; l'utilisateur ne remplit rien, le serveur bascule sur la plage et rejette `range_min` vide.

- Placeholder `Valeurs` préfixé `ex.` pour qu'il se lise clairement comme un exemple.
- Nouvelle phrase d'aide sous le champ : « Sépare les valeurs par des virgules… ».
- Nouveau message côté serveur quand `Valeurs` et la plage sont vides : « Remplis « Valeurs »…, ou ouvre « Générer la liste à partir d'une plage »… ». Les trois erreurs partielles de la plage portent maintenant « de la plage » pour distinguer de l'`Objectif min`.

## 2026-12-02 - Échelles gérées par Praxis visibles (v0.7.1)

**2026-12-02 | 10:50**

La page `Échelles` affiche maintenant la section `Gérées par Praxis` avec la `Note de la journée` (clé `note-journee`, valeurs Fibonacci `1, 2, 3, 5, 8, 13`).

- Nouveau helper `SystemScales()` et section lecture-seule dans `templates/scales.html`. Aucun formulaire, aucun bouton: la ligne ne peut être ni modifiée ni supprimée (le blocage existait déjà côté serveur dans `SaveMeasurement`/`DeleteMeasurement`).
- Aucun changement de schéma, de sauvegarde, ni de route.

## 2026-12-02 - Mesures / Échelles séparées (v0.7.0)

**2026-12-02 | 10:15**

Séparation du menu `Mesures` en deux pages distinctes : `Mesures` pour les valeurs continues (sommeil, cafés, poids, …) et `Échelles` pour les valeurs choisies dans une liste fixe (ex. productivité sur Fibonacci 1, 2, 3, 5, 8, 13).

- Même table `measurements` en base, filtrée par `kind` dans chaque page. Aucune migration de données; les anciennes mesures restent à leur place, la ligne système `note-journee` reste cachée.
- Formulaire `Mesures`: Nom · Unité · Précision · Objectif min/max · Aide, plus un `<details>Options avancées</details>` pour les bornes dures `Min`/`Max`. Laissées vides, elles retombent sur les sentinelles 0 / 1 000 000; lorsqu'elles sont modifiées, le bloc avancé s'ouvre automatiquement en édition.
- Formulaire `Échelles`: Nom · Valeurs (liste explicite, ex. `1, 2, 3, 5, 8, 13`) · Aide · Objectif min/max. Un bloc replié `Générer la liste à partir d'une plage` permet de saisir `Min`/`Pas`/`Max` à la place; le serveur expanse la plage en liste explicite au moment d'enregistrer et refuse les listes hors `[2, 20]` ou les pas qui ne divisent pas la plage.
- Routes additionnelles `/scales`, `POST /scales`, `POST /scales/delete`, `POST /scales/reorder`. `POST /measurements` ne reçoit plus le champ `kind` (il vaut toujours `numeric`). Les anciennes URLs `/measurements` restent pour les Mesures.
- Le menu `Réglages` liste les deux entrées. La barre d'onglets conserve `Réglages` actif pour les sous-pages `Mesures`, `Échelles`, `Habitudes`.
- JS supprimé: `static/measurements.js` n'est plus nécessaire (plus de bascule `kind`). La section avancée est gérée par `<details>` natif.
- Tests: ajout de `TestMeasurementsSplitByKind` (filtrage par kind + exclusion de la ligne système) et `TestExpandScaleRange` (shorthand, pas, bornes). `go vet` et `go test ./...` passent.
- Vérif navigateur (Playwright iPhone 13): page `Réglages` liste Mesures + Échelles, création d'une Mesure sans Min/Max avec sentinelles cachées, création d'une Échelle via liste explicite et via plage (`1, 1, 5 → 1, 2, 3, 4, 5`), rendu Journée des deux échelles en rangée de radios.

## 2026-12-02 - Mesures d'échelle (v0.6.0)

**2026-12-02 | 09:05**

Ajout d'un type de mesure «échelle», pour saisir une valeur issue d'une liste fixe (ex. Fibonacci 1, 2, 3, 5, 8, 13).

- Nouvelles colonnes additives sur `measurements`: `kind` (`numeric`|`scale`, défaut `numeric`) et `scale_values` (JSON de la liste). Rollback vers v0.5.x: la base reste lisible, les mesures existantes restent `numeric`.
- Validation: liste de 2 à 20 valeurs strictement croissantes et finies; une valeur enregistrée doit faire partie de la liste; tout objectif doit figurer dans la liste; rétrécir une liste existante au point de rejeter une valeur déjà enregistrée est refusé; changer le type d'une mesure existante est refusé.
- Formulaire Mesures: sélecteur de type + champ « Valeurs » (ex. `1, 2, 3, 5, 8, 13`). Un petit `static/measurements.js` (CSP-safe, défer) masque les champs numériques quand on choisit Échelle; le fallback sans JS est géré côté serveur.
- Journée: une mesure d'échelle apparaît comme une rangée de radios (plus un radio « — » pour effacer), identique aux radios de la note de la journée.
- Note de la journée: migrée vers une mesure d'échelle système `note-journee` (1, 2, 3, 5, 8, 13), masquée du menu `/measurements`, des `Tendances` et des listes utilisateur. La colonne `days.rating` reste comme miroir de rollback: `SaveDay` écrit les deux, et `legacyBackfill` rapatrie les notes historiques au premier démarrage. L'UI de la journée (fieldset `rating`) n'a pas changé.
- Tendances: le chart d'une mesure d'échelle utilise les valeurs de la liste comme ticks d'axe (lignes + points, jamais de barres). Le chart de la note utilise désormais le même tracé générique, ce qui règle au passage les ticks Fibonacci.
- Tests: scale CRUD, valeurs hors liste, modification de liste, changement de type refusé, mirror bidirectionnel `days.rating` ↔ `measurement_values[note-journee]`, suppression/édition de la ligne système refusées. `go vet` et `go test ./...` passent.
- Vérif navigateur (Playwright, iPhone 13 sur image locale): création d'une mesure Fibonacci, 7 radios (vide + 6 valeurs), persistance d'une valeur, effacement, note de la journée lue depuis la mesure, axe Tendances exact `1,2,3,5,8,13`.

## 2026-11-25 - Generic measurements

**2026-11-25**

- Replaced the hard-coded sleep and coffee trackers with generic daily measurements, managed on a new top-level `Mesures` page.
- Each measurement has a stable key, name, unit, precision, bounds, optional target range, help text, order, opt-in reminder, and archival. Measurements with values can only be archived; definition changes that exclude recorded values are rejected.
- Migrated sleep and coffee into seeded `Sommeil` and `Cafés` measurements, kept the legacy columns as a rollback mirror, and rehearsed upgrade, v0.2.1 rollback, and re-upgrade on a copy of production data.
- `Journée`, `Tendances`, reminders, `/export.csv`, and the new long-form `/measurements.csv` now read the generic tables. The homelab Grafana dashboard gets a measurement selector.

## 2026-11-25 - Settings for reminders

**2026-11-25**

- Added the top-level `Paramètres` page to the desktop and mobile navigation.
- Moved the per-device Web Push reminder controls from `Tendances` to `Paramètres`; the reminder remains fixed at 20:00 America/Toronto.
- Kept the root-scoped service worker, VAPID flow, and enabled, disabled, unsupported, denied, loading, and error states unchanged.
- Added route and navigation coverage to ensure `Tendances` has no reminder UI and `Paramètres` has the working reminder controls.

## 2026-11-25 - Sleep and coffee tracking

**2026-11-25 | 08:33**

Released sleep and coffee tracking with trends and Web Push reminders (v0.2.0, v0.2.1).

- Added nullable sleep and coffee fields through an additive SQLite migration, saved atomically with habits.
- Added the Tendances page with 30-day charts, goals, and per-device push opt-in.
- Added an evening Web Push reminder when a measurement is missing, with same-day catch-up.
- Fixed mobile push in v0.2.1: root-scoped service worker and installable web-app manifest.

### Next step

- Decide whether to catch up a missed reminder after an overnight outage.
