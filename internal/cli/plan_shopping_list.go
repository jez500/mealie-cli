// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Novel feature: build one consolidated shopping list by merging and deduping
// the ingredients of every recipe planned in a date window. Hand-authored.
// See research.json novel_features ("Consolidated shopping list from plan").
//
// By default it prints the consolidated list. With --push <listId> it creates
// note items on a real Mealie shopping list (opt-in side effect; short-circuited
// under the Printing Press verify environment).

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jez500/mealie-cli/internal/client"
	"github.com/jez500/mealie-cli/internal/cliutil"
	"github.com/jez500/mealie-cli/internal/store"

	"github.com/spf13/cobra"
)

type shoppingItem struct {
	Food    string   `json:"food"`
	Lines   []string `json:"lines"`
	Recipes []string `json:"recipes"`
}

type shoppingListView struct {
	From            string         `json:"from"`
	Days            int            `json:"days"`
	PlannedEntries  int            `json:"planned_entries"`
	LinkedRecipes   int            `json:"linked_recipes"`
	UnlinkedEntries int            `json:"unlinked_entries"`
	FetchFailures   int            `json:"fetch_failures"`
	Items           []shoppingItem `json:"items"`
	Pushed          int            `json:"pushed,omitempty"`
	PushList        string         `json:"push_list,omitempty"`
	Note            string         `json:"note,omitempty"`
}

func newNovelPlanShoppingListCmd(flags *rootFlags) *cobra.Command {
	var days int
	var fromFlag string
	var dbPath string
	var pushList string

	cmd := &cobra.Command{
		Use:   "shopping-list",
		Short: "Merge and dedupe ingredients across every recipe planned in a date window into one shopping list.",
		Long: `Collect every recipe planned in a date window and merge their ingredients into
one deduplicated shopping list, so a week of meals becomes a single shopping run.

Defaults to the next 7 days starting today; use --from and --days to choose a
different window. Plan entries that are not linked to a recipe (free-text
titles) are counted and reported but cannot contribute ingredients.

By default the consolidated list is printed. Pass --push <shoppingListId> to
create note items on a real Mealie shopping list instead.

Ingredients are hydrated from each recipe's detail endpoint and cached locally;
run 'mealie sync' first to populate the meal plan and recipe list.`,
		Example: "  mealie plan shopping-list --days 7\n  mealie plan shopping-list --from 2026-02-15 --days 7 --json\n  mealie plan shopping-list --days 7 --push 1a2b3c-shoppinglist-id",
		Annotations: map[string]string{"mcp:read-only": "false"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if days <= 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--days must be a positive number"))
			}
			from, err := resolvePlanFrom(fromFlag)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("invalid --from date %q: use YYYY-MM-DD", fromFlag))
			}

			out := cmd.OutOrStdout()
			if dbPath == "" {
				dbPath = defaultDBPath("mealie")
			}
			db, err := store.OpenWithContext(cmd.Context(), dbPath)
			if err != nil {
				return fmt.Errorf("opening local database: %w\nRun 'mealie sync' first.", err)
			}
			defer db.Close()

			entries, err := loadMealPlanWindow(db, from, days)
			if err != nil {
				return fmt.Errorf("reading meal plan: %w", err)
			}

			// Index synced recipes by slug for quick lookup.
			recipes, err := loadStoreRecipes(db)
			if err != nil {
				return fmt.Errorf("reading recipes: %w", err)
			}
			bySlug := map[string]mealieRecipe{}
			for _, r := range recipes {
				bySlug[r.Slug] = r
			}

			c, cerr := flags.newClient()
			if cerr != nil {
				c = nil
			}

			view := shoppingListView{
				From:  from.Format(planDateLayout),
				Days:  days,
				Items: []shoppingItem{},
			}
			view.PlannedEntries = len(entries)

			var hydrated []mealieRecipe
			seenRecipe := map[string]bool{}
			for _, e := range entries {
				if !e.hasRecipe() || e.RecipeSlug == "" {
					if !e.hasRecipe() {
						view.UnlinkedEntries++
					}
					continue
				}
				if seenRecipe[e.RecipeSlug] {
					continue
				}
				seenRecipe[e.RecipeSlug] = true
				view.LinkedRecipes++

				r, ok := bySlug[e.RecipeSlug]
				if !ok {
					r = mealieRecipe{Slug: e.RecipeSlug, Name: e.RecipeName}
				}
				full, _, herr := hydrateIngredients(cmd.Context(), c, db, r)
				if herr != nil {
					view.FetchFailures++
					continue
				}
				hydrated = append(hydrated, full)
			}

			view.Items = aggregateShoppingItems(hydrated)

			if len(view.Items) == 0 {
				view.Note = "no linked recipes in this window contributed ingredients; meal-plan entries may be free-text titles only"
			}

			// Optional side effect: push to a real shopping list.
			if pushList != "" && len(view.Items) > 0 {
				view.PushList = pushList
				if cliutil.IsVerifyEnv() {
					fmt.Fprintf(cmd.ErrOrStderr(), "would push %d item(s) to shopping list %s\n", len(view.Items), pushList)
				} else if c == nil {
					return fmt.Errorf("--push needs API access; configure MEALIE_BASE_URL and MEALIE_API_TOKEN")
				} else {
					n, perr := pushShoppingItems(cmd, c, pushList, view.Items)
					if perr != nil {
						return fmt.Errorf("pushing items: %w", perr)
					}
					view.Pushed = n
				}
			}

			if view.FetchFailures > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d recipe(s) could not be hydrated and were skipped\n", view.FetchFailures)
			}

			if flags.asJSON {
				return printJSONFiltered(out, view, flags)
			}
			fmt.Fprintf(out, "Shopping list for %s (%d day(s)): %d ingredient(s) from %d recipe(s)\n",
				view.From, view.Days, len(view.Items), view.LinkedRecipes)
			if view.UnlinkedEntries > 0 {
				fmt.Fprintf(out, "(%d plan entr%s had no linked recipe)\n", view.UnlinkedEntries, plural(view.UnlinkedEntries, "y", "ies"))
			}
			fmt.Fprintln(out)
			for _, it := range view.Items {
				line := it.Food
				if len(it.Lines) > 0 {
					line = strings.Join(it.Lines, "; ")
				}
				fmt.Fprintf(out, "  - %s\n", line)
			}
			if view.Pushed > 0 {
				fmt.Fprintf(out, "\nPushed %d item(s) to shopping list %s\n", view.Pushed, view.PushList)
			}
			if view.Note != "" {
				fmt.Fprintln(out, view.Note)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 7, "Number of days in the window")
	cmd.Flags().StringVar(&fromFlag, "from", "", "Start date YYYY-MM-DD (default today)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path")
	cmd.Flags().StringVar(&pushList, "push", "", "Create note items on this Mealie shopping list ID instead of just printing")
	return cmd
}

// aggregateShoppingItems merges the ingredients of several recipes into one
// deduplicated shopping list keyed by normalized food name, recording the
// distinct display lines and contributing recipes for each. Pure function:
// no IO, so it is unit-tested directly.
func aggregateShoppingItems(recipes []mealieRecipe) []shoppingItem {
	agg := map[string]*shoppingItem{}
	order := []string{}
	for _, r := range recipes {
		label := r.Name
		if label == "" {
			label = r.Slug
		}
		for _, ing := range r.Ingredients {
			key := normalizeFood(ing.Food)
			if key == "" {
				key = normalizeFood(ing.Display)
			}
			if key == "" {
				continue
			}
			it := agg[key]
			if it == nil {
				name := ing.Food
				if name == "" {
					name = ing.Display
				}
				it = &shoppingItem{Food: name}
				agg[key] = it
				order = append(order, key)
			}
			if d := strings.TrimSpace(ing.Display); d != "" && !contains(it.Lines, d) {
				it.Lines = append(it.Lines, d)
			}
			if label != "" && !contains(it.Recipes, label) {
				it.Recipes = append(it.Recipes, label)
			}
		}
	}
	items := make([]shoppingItem, 0, len(order))
	for _, k := range order {
		items = append(items, *agg[k])
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Food < items[j].Food })
	return items
}

// pushShoppingItems creates note-only items on a Mealie shopping list via the
// bulk-create endpoint. Each consolidated ingredient becomes one note item.
func pushShoppingItems(cmd *cobra.Command, c *client.Client, listID string, items []shoppingItem) (int, error) {
	payload := make([]map[string]any, 0, len(items))
	for _, it := range items {
		note := it.Food
		if len(it.Lines) > 0 {
			note = strings.Join(it.Lines, "; ")
		}
		payload = append(payload, map[string]any{
			"shoppingListId": listID,
			"note":           note,
			"isFood":         false,
		})
	}
	if len(payload) == 0 {
		return 0, nil
	}
	_, status, err := c.Post(cmd.Context(), "/api/households/shopping/items/create-bulk", payload)
	if err != nil {
		return 0, err
	}
	if status >= 400 {
		return 0, fmt.Errorf("shopping list bulk-create returned HTTP %d", status)
	}
	return len(payload), nil
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}
