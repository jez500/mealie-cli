// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

func TestParseRecipeDetail(t *testing.T) {
	raw := json.RawMessage(`{
		"slug": "veg-soup",
		"name": "Veg Soup",
		"rating": 4,
		"image": "abc",
		"tags": [{"name": "soup"}, {"name": "vegan"}],
		"recipeCategory": [{"name": "dinner"}],
		"recipeIngredient": [
			{"display": "2 carrots", "food": {"name": "carrot"}, "quantity": 2, "unit": {"name": "whole"}},
			{"display": "1 onion", "food": {"name": "onion"}}
		]
	}`)
	r := parseRecipe(raw)
	if r.Slug != "veg-soup" || r.Name != "Veg Soup" {
		t.Fatalf("bad identity: %+v", r)
	}
	if !r.HasImage {
		t.Errorf("expected HasImage true")
	}
	if r.Rating == nil || *r.Rating != 4 {
		t.Errorf("expected rating 4, got %v", r.Rating)
	}
	if len(r.Tags) != 2 || r.Tags[0] != "soup" {
		t.Errorf("bad tags: %v", r.Tags)
	}
	if len(r.Categories) != 1 || r.Categories[0] != "dinner" {
		t.Errorf("bad categories: %v", r.Categories)
	}
	if !r.hasIngredients() || len(r.Ingredients) != 2 {
		t.Fatalf("expected 2 ingredients, got %d", len(r.Ingredients))
	}
	if r.Ingredients[0].Food != "carrot" || r.Ingredients[0].Quantity != 2 {
		t.Errorf("bad ingredient[0]: %+v", r.Ingredients[0])
	}
}

func TestParseRecipeSummaryHasNoIngredients(t *testing.T) {
	raw := json.RawMessage(`{"slug":"s","name":"S","image":null,"tags":[],"recipeCategory":[],"recipeIngredient":[]}`)
	r := parseRecipe(raw)
	if r.hasIngredients() {
		t.Errorf("summary should have no ingredients")
	}
	if r.HasImage {
		t.Errorf("null image should be HasImage=false")
	}
}

func TestIngredientMatches(t *testing.T) {
	tests := []struct {
		name string
		ing  mealieIngredient
		have []string
		want bool
	}{
		{"exact food", mealieIngredient{Food: "onion"}, []string{"onion"}, true},
		{"have superset of food", mealieIngredient{Food: "onion"}, []string{"red onion"}, true},
		{"food superset of have", mealieIngredient{Food: "spring onion"}, []string{"onion"}, true},
		{"display fallback", mealieIngredient{Display: "2 cups flour"}, []string{"flour"}, true},
		{"no match", mealieIngredient{Food: "carrot"}, []string{"beef"}, false},
		{"empty have", mealieIngredient{Food: "carrot"}, []string{""}, false},
		{"case insensitive", mealieIngredient{Food: "Garlic"}, []string{"GARLIC"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ingredientMatches(tc.ing, tc.have); got != tc.want {
				t.Errorf("ingredientMatches(%+v, %v) = %v, want %v", tc.ing, tc.have, got, tc.want)
			}
		})
	}
}
