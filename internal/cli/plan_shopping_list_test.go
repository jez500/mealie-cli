// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

func TestAggregateShoppingItems(t *testing.T) {
	recipes := []mealieRecipe{
		{
			Slug: "soup", Name: "Soup",
			Ingredients: []mealieIngredient{
				{Food: "onion", Display: "1 onion"},
				{Food: "carrot", Display: "2 carrots"},
			},
		},
		{
			Slug: "curry", Name: "Curry",
			Ingredients: []mealieIngredient{
				{Food: "onion", Display: "2 onions"},
				{Food: "rice", Display: "1 cup rice"},
			},
		},
	}
	items := aggregateShoppingItems(recipes)
	// onion, carrot, rice => 3 distinct foods.
	if len(items) != 3 {
		t.Fatalf("expected 3 deduped items, got %d: %+v", len(items), items)
	}
	// Sorted by food name: carrot, onion, rice.
	if items[0].Food != "carrot" || items[1].Food != "onion" || items[2].Food != "rice" {
		t.Errorf("unexpected ordering: %+v", items)
	}
	// onion appears in both recipes with two distinct display lines.
	var onion *shoppingItem
	for i := range items {
		if items[i].Food == "onion" {
			onion = &items[i]
		}
	}
	if onion == nil {
		t.Fatal("missing onion")
	}
	if len(onion.Recipes) != 2 {
		t.Errorf("expected onion in 2 recipes, got %v", onion.Recipes)
	}
	if len(onion.Lines) != 2 {
		t.Errorf("expected 2 distinct onion lines, got %v", onion.Lines)
	}
}

func TestAggregateShoppingItemsEmpty(t *testing.T) {
	if got := aggregateShoppingItems(nil); len(got) != 0 {
		t.Errorf("expected empty, got %+v", got)
	}
}
