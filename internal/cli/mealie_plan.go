// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored helpers for reading Mealie meal-plan entries out of the local
// mirror, shared by `plan week` and `plan shopping-list`.

package cli

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/jez500/mealie-cli/internal/store"
)

const planDateLayout = "2006-01-02"

// mealPlanEntry is a normalized meal-plan row.
type mealPlanEntry struct {
	Date       string `json:"date"`
	EntryType  string `json:"entryType,omitempty"`
	Title      string `json:"title,omitempty"`
	Text       string `json:"text,omitempty"`
	RecipeID   string `json:"recipeId,omitempty"`
	RecipeSlug string `json:"recipeSlug,omitempty"`
	RecipeName string `json:"recipeName,omitempty"`
}

// hasRecipe reports whether this entry links to a real recipe (vs a free-text
// title-only plan entry).
func (e mealPlanEntry) hasRecipe() bool { return e.RecipeSlug != "" || e.RecipeID != "" }

// label is the best human description of a plan entry.
func (e mealPlanEntry) label() string {
	switch {
	case e.RecipeName != "":
		return e.RecipeName
	case e.Title != "":
		return e.Title
	case e.Text != "":
		return e.Text
	default:
		return "(untitled)"
	}
}

func parseMealPlanEntry(raw json.RawMessage) mealPlanEntry {
	var obj struct {
		Date      string `json:"date"`
		EntryType string `json:"entryType"`
		Title     string `json:"title"`
		Text      string `json:"text"`
		RecipeID  string `json:"recipeId"`
		Recipe    *struct {
			Slug string `json:"slug"`
			Name string `json:"name"`
		} `json:"recipe"`
	}
	_ = json.Unmarshal(raw, &obj)
	e := mealPlanEntry{
		Date:      obj.Date,
		EntryType: obj.EntryType,
		Title:     obj.Title,
		Text:      obj.Text,
		RecipeID:  obj.RecipeID,
	}
	if obj.Recipe != nil {
		e.RecipeSlug = obj.Recipe.Slug
		e.RecipeName = obj.Recipe.Name
	}
	return e
}

// loadMealPlanWindow returns meal-plan entries with a date in [from, from+days)
// sorted by date then entry type. The local resource_type is
// "households-mealplans".
func loadMealPlanWindow(db *store.Store, from time.Time, days int) ([]mealPlanEntry, error) {
	rows, err := db.List("households-mealplans", 1<<30)
	if err != nil {
		return nil, err
	}
	start := from.Truncate(24 * time.Hour)
	end := start.AddDate(0, 0, days)
	out := make([]mealPlanEntry, 0, len(rows))
	for _, raw := range rows {
		e := parseMealPlanEntry(raw)
		if e.Date == "" {
			continue
		}
		d, perr := time.Parse(planDateLayout, e.Date)
		if perr != nil {
			continue
		}
		if d.Before(start) || !d.Before(end) {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].EntryType < out[j].EntryType
	})
	return out, nil
}

// resolvePlanFrom parses a --from value or defaults to today (local date).
func resolvePlanFrom(fromFlag string) (time.Time, error) {
	if fromFlag == "" {
		now := time.Now()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local), nil
	}
	return time.Parse(planDateLayout, fromFlag)
}
