// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"testing"
)

func TestParseRecipeMissingMetadata(t *testing.T) {
	// A recipe with no tags, no category, no image.
	raw := json.RawMessage(`{"slug":"bare","name":"Bare","image":null,"tags":[],"recipeCategory":[]}`)
	r := parseRecipe(raw)
	if len(r.Tags) != 0 {
		t.Errorf("expected no tags, got %v", r.Tags)
	}
	if len(r.Categories) != 0 {
		t.Errorf("expected no categories, got %v", r.Categories)
	}
	if r.HasImage {
		t.Errorf("expected HasImage false")
	}
}

func TestParseRecipeWithMetadata(t *testing.T) {
	raw := json.RawMessage(`{"slug":"full","name":"Full","image":"img","tags":[{"name":"x"}],"recipeCategory":[{"name":"y"}]}`)
	r := parseRecipe(raw)
	if len(r.Tags) != 1 || len(r.Categories) != 1 || !r.HasImage {
		t.Errorf("expected fully-populated recipe, got %+v", r)
	}
}

func TestContains(t *testing.T) {
	if !contains([]string{"a", "b"}, "b") {
		t.Errorf("expected contains true")
	}
	if contains([]string{"a", "b"}, "c") {
		t.Errorf("expected contains false")
	}
	if contains(nil, "x") {
		t.Errorf("nil slice should not contain")
	}
}
