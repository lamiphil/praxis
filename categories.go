package main

import (
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"
)

// Category groups habits, suivis and measurements on Journée and in the
// settings. It is purely visual: whether a habit counts toward the score is a
// separate per-habit flag (habits.counts).
type Category struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	Emoji            string `json:"emoji"`
	Color            string `json:"color"`
	Position         int    `json:"position"`
	HabitCount       int    `json:"habitCount"`
	MeasurementCount int    `json:"measurementCount"`
}

// categoryColors is the fixed palette. The web app maps each key to a light
// and a dark tint, so a stored value never needs an inline style.
var categoryColors = []string{"green", "teal", "blue", "violet", "pink", "red", "orange", "yellow", "gray"}

func validCategoryColor(color string) bool {
	for _, c := range categoryColors {
		if c == color {
			return true
		}
	}
	return false
}

const categorySchema = `
CREATE TABLE IF NOT EXISTS categories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    emoji TEXT NOT NULL DEFAULT '',
    color TEXT NOT NULL DEFAULT 'gray',
    position INTEGER NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);`

func (s *Store) Categories() ([]Category, error) {
	rows, err := s.db.Query(`
SELECT c.id, c.name, c.emoji, c.color, c.position,
       (SELECT COUNT(*) FROM habits h WHERE h.category_id = c.id),
       (SELECT COUNT(*) FROM measurements m WHERE m.category_id = c.id)
FROM categories c ORDER BY c.position, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Emoji, &c.Color, &c.Position, &c.HabitCount, &c.MeasurementCount); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

// SaveCategory creates (ID 0) or updates a category and returns its id.
func (s *Store) SaveCategory(c Category) (int64, error) {
	c.Name = strings.TrimSpace(c.Name)
	c.Emoji = strings.TrimSpace(c.Emoji)
	c.Color = strings.TrimSpace(c.Color)
	if c.Name == "" {
		return 0, errors.New("donne un nom à la catégorie")
	}
	if utf8.RuneCountInString(c.Name) > 40 {
		return 0, errors.New("nom de catégorie trop long")
	}
	// An emoji may be several code points (skin tone, ZWJ sequences).
	if utf8.RuneCountInString(c.Emoji) > 8 || len(c.Emoji) > 32 {
		return 0, errors.New("emoji invalide")
	}
	if c.Color == "" {
		c.Color = "gray"
	}
	if !validCategoryColor(c.Color) {
		return 0, errors.New("couleur invalide")
	}
	if c.ID == 0 {
		result, err := s.db.Exec(`
INSERT INTO categories (name, emoji, color, position)
VALUES (?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM categories))`, c.Name, c.Emoji, c.Color)
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	}
	result, err := s.db.Exec("UPDATE categories SET name = ?, emoji = ?, color = ? WHERE id = ?", c.Name, c.Emoji, c.Color, c.ID)
	if err != nil {
		return 0, err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return 0, err
	} else if changed == 0 {
		return 0, sql.ErrNoRows
	}
	return c.ID, nil
}

// DeleteCategory removes a category. Its items keep their data and simply
// become uncategorized.
func (s *Store) DeleteCategory(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range []string{
		"UPDATE habits SET category_id = NULL WHERE category_id = ?",
		"UPDATE measurements SET category_id = NULL WHERE category_id = ?",
	} {
		if _, err := tx.Exec(stmt, id); err != nil {
			return err
		}
	}
	result, err := tx.Exec("DELETE FROM categories WHERE id = ?", id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (s *Store) ReorderCategories(ids []int64) error { return s.reorder("categories", ids) }

// validateCategoryRef accepts nil (no category) or an existing id.
func validateCategoryRef(q interface {
	QueryRow(string, ...any) *sql.Row
}, id *int64) error {
	if id == nil {
		return nil
	}
	var one int
	err := q.QueryRow("SELECT 1 FROM categories WHERE id = ?", *id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("catégorie inconnue")
	}
	return err
}

func nullableID(id *int64) any {
	if id == nil {
		return nil
	}
	return *id
}

func scanNullableID(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	id := v.Int64
	return &id
}
