# Praxis - Log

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
