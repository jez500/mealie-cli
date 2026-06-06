// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseMealPlanEntry(t *testing.T) {
	raw := json.RawMessage(`{"date":"2026-02-15","entryType":"dinner","title":"Soup Night","recipe":{"slug":"veg-soup","name":"Veg Soup"}}`)
	e := parseMealPlanEntry(raw)
	if e.Date != "2026-02-15" || e.EntryType != "dinner" {
		t.Fatalf("bad entry: %+v", e)
	}
	if !e.hasRecipe() || e.RecipeSlug != "veg-soup" {
		t.Errorf("expected linked recipe, got %+v", e)
	}
	if e.label() != "Veg Soup" {
		t.Errorf("expected recipe name label, got %q", e.label())
	}
}

func TestParseMealPlanEntryTitleOnly(t *testing.T) {
	raw := json.RawMessage(`{"date":"2026-02-16","entryType":"lunch","title":"Leftovers","recipe":null}`)
	e := parseMealPlanEntry(raw)
	if e.hasRecipe() {
		t.Errorf("title-only entry should not report a recipe")
	}
	if e.label() != "Leftovers" {
		t.Errorf("expected title label, got %q", e.label())
	}
}

func TestResolvePlanFrom(t *testing.T) {
	got, err := resolvePlanFrom("2026-02-15")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Format(planDateLayout) != "2026-02-15" {
		t.Errorf("expected 2026-02-15, got %s", got.Format(planDateLayout))
	}

	// Empty defaults to today (local midnight).
	def, err := resolvePlanFrom("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	now := time.Now()
	if def.Year() != now.Year() || def.Month() != now.Month() || def.Day() != now.Day() {
		t.Errorf("empty --from should default to today, got %s", def.Format(planDateLayout))
	}

	if _, err := resolvePlanFrom("not-a-date"); err == nil {
		t.Errorf("expected error for malformed date")
	}
}

func TestPlural(t *testing.T) {
	if plural(1, "y", "ies") != "y" {
		t.Errorf("plural(1) wrong")
	}
	if plural(2, "y", "ies") != "ies" {
		t.Errorf("plural(2) wrong")
	}
}
