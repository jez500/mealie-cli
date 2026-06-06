// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Hand-authored helpers shared by the novel local-store commands (cook-now,
// stats, untagged, plan week, plan shopping-list). These parse the Mealie
// recipe and meal-plan shapes out of the local SQLite mirror and, where a
// command needs ingredient detail that the /api/recipes list view omits,
// hydrate full recipe details from the API and cache them back into the store.

package cli

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/jez500/mealie-cli/internal/client"
	"github.com/jez500/mealie-cli/internal/store"
)

// mealieRecipe is a normalized view over a Mealie recipe object, tolerant of
// both the slim list-view summary and the full detail payload.
type mealieRecipe struct {
	Slug        string              `json:"slug"`
	Name        string              `json:"name"`
	Rating      *float64            `json:"rating,omitempty"`
	HasImage    bool                `json:"has_image"`
	Tags        []string            `json:"tags"`
	Categories  []string            `json:"categories"`
	Ingredients []mealieIngredient  `json:"ingredients,omitempty"`
}

// mealieIngredient is a normalized recipe ingredient line.
type mealieIngredient struct {
	Display  string  `json:"display"`
	Food     string  `json:"food,omitempty"`
	Note     string  `json:"note,omitempty"`
	Unit     string  `json:"unit,omitempty"`
	Quantity float64 `json:"quantity,omitempty"`
}

// hasIngredients reports whether the recipe carries ingredient detail. The
// /api/recipes list view returns an empty recipeIngredient array, so this is
// how callers decide whether hydration is required.
func (r mealieRecipe) hasIngredients() bool { return len(r.Ingredients) > 0 }

// parseRecipe decodes a stored recipe JSON blob into a mealieRecipe. It never
// errors on missing optional fields; absent data becomes the zero value.
func parseRecipe(raw json.RawMessage) mealieRecipe {
	var obj struct {
		Slug   string `json:"slug"`
		Name   string `json:"name"`
		Rating *float64 `json:"rating"`
		Image  any    `json:"image"`
		Tags   []struct {
			Name string `json:"name"`
		} `json:"tags"`
		RecipeCategory []struct {
			Name string `json:"name"`
		} `json:"recipeCategory"`
		RecipeIngredient []struct {
			Display string `json:"display"`
			Note    string `json:"note"`
			Title   string `json:"title"`
			Quantity *float64 `json:"quantity"`
			Food    *struct {
				Name string `json:"name"`
			} `json:"food"`
			Unit *struct {
				Name         string `json:"name"`
				Abbreviation string `json:"abbreviation"`
			} `json:"unit"`
		} `json:"recipeIngredient"`
	}
	_ = json.Unmarshal(raw, &obj)

	r := mealieRecipe{
		Slug:   obj.Slug,
		Name:   obj.Name,
		Rating: obj.Rating,
	}
	if s, ok := obj.Image.(string); ok && s != "" {
		r.HasImage = true
	}
	for _, t := range obj.Tags {
		if t.Name != "" {
			r.Tags = append(r.Tags, t.Name)
		}
	}
	for _, c := range obj.RecipeCategory {
		if c.Name != "" {
			r.Categories = append(r.Categories, c.Name)
		}
	}
	for _, ing := range obj.RecipeIngredient {
		mi := mealieIngredient{Note: ing.Note}
		if ing.Food != nil {
			mi.Food = ing.Food.Name
		}
		if ing.Unit != nil {
			if ing.Unit.Name != "" {
				mi.Unit = ing.Unit.Name
			} else {
				mi.Unit = ing.Unit.Abbreviation
			}
		}
		if ing.Quantity != nil {
			mi.Quantity = *ing.Quantity
		}
		mi.Display = strings.TrimSpace(ingredientDisplay(ing.Display, ing.Title, mi))
		if mi.Display == "" && mi.Food == "" {
			continue
		}
		r.Ingredients = append(r.Ingredients, mi)
	}
	return r
}

func ingredientDisplay(display, title string, mi mealieIngredient) string {
	if display != "" {
		return display
	}
	parts := make([]string, 0, 3)
	if mi.Unit != "" {
		parts = append(parts, mi.Unit)
	}
	if mi.Food != "" {
		parts = append(parts, mi.Food)
	}
	if mi.Note != "" {
		parts = append(parts, mi.Note)
	}
	if len(parts) == 0 {
		return title
	}
	return strings.Join(parts, " ")
}

// loadStoreRecipes returns every recipe currently in the local mirror.
func loadStoreRecipes(db *store.Store) ([]mealieRecipe, error) {
	rows, err := db.List("recipes", 1<<30)
	if err != nil {
		return nil, err
	}
	out := make([]mealieRecipe, 0, len(rows))
	for _, raw := range rows {
		r := parseRecipe(raw)
		if r.Slug == "" {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// hydrateIngredients ensures a recipe has ingredient detail, fetching
// /api/recipes/{slug} and caching the full payload back into the store on a
// miss. The cached copy means subsequent runs are fully offline. A nil client
// disables fetching (offline-only mode): recipes without cached ingredients are
// returned unchanged.
func hydrateIngredients(ctx context.Context, c *client.Client, db *store.Store, r mealieRecipe) (mealieRecipe, bool, error) {
	if r.hasIngredients() {
		return r, false, nil
	}
	if c == nil {
		return r, false, nil
	}
	data, err := c.Get(ctx, "/api/recipes/"+url.PathEscape(r.Slug), nil)
	if err != nil {
		return r, false, err
	}
	full := parseRecipe(data)
	full.Slug = r.Slug // defend against an unexpected empty slug in the detail payload
	if db != nil {
		// Best-effort cache; a write failure must not fail the read command.
		_ = db.UpsertRecipes(data)
	}
	return full, true, nil
}

// normalizeFood lowercases and trims an ingredient/food token for matching.
func normalizeFood(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ingredientMatches reports whether an ingredient is satisfied by any of the
// have-tokens. It matches the food name first, then falls back to the display
// text, using substring containment in either direction so "onion" matches
// "red onion" and "spring onions" matches "onion".
func ingredientMatches(ing mealieIngredient, have []string) bool {
	food := normalizeFood(ing.Food)
	display := normalizeFood(ing.Display)
	for _, h := range have {
		h = normalizeFood(h)
		if h == "" {
			continue
		}
		if food != "" && (strings.Contains(food, h) || strings.Contains(h, food)) {
			return true
		}
		if display != "" && strings.Contains(display, h) {
			return true
		}
	}
	return false
}
