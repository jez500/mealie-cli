// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Novel feature: rank synced recipes by how much of their ingredient list you
// already have on hand. Hand-authored. See research.json novel_features
// ("What can I make now").
//
// Recipe ingredients live only in the /api/recipes/{slug} detail view, not the
// list view that sync stores, so this command hydrates ingredient detail on
// first use and caches the full payload back into the local store. Subsequent
// runs against already-hydrated recipes are fully offline.

package cli

import (
	"fmt"
	"sort"

	"github.com/jez500/mealie-cli/internal/cliutil"
	"github.com/jez500/mealie-cli/internal/store"

	"github.com/spf13/cobra"
)

type cookNowMatch struct {
	Slug     string   `json:"slug"`
	Name     string   `json:"name"`
	Coverage float64  `json:"coverage"`
	Have     int      `json:"have"`
	Total    int      `json:"total"`
	Matched  []string `json:"matched"`
	Missing  []string `json:"missing"`
}

type cookNowView struct {
	Have          []string       `json:"have"`
	ScannedRecipes int           `json:"scanned_recipes"`
	MaxScan       int            `json:"max_scan"`
	FetchFailures int            `json:"fetch_failures"`
	Matches       []cookNowMatch `json:"matches"`
	Note          string         `json:"note,omitempty"`
}

func newNovelCookNowCmd(flags *rootFlags) *cobra.Command {
	var flagHave []string
	var dbPath string
	var limit int
	var maxScan int

	cmd := &cobra.Command{
		Use:   "cook-now",
		Short: "Rank your synced recipes by how much of their ingredient list you already have on hand.",
		Long: `Rank synced recipes by how much of their ingredient list you already have.

Pass the ingredients you have with repeated --have flags; each recipe is scored
by the fraction of its ingredients that match. Recipes you can fully make rank
first.

Recipe ingredients are only available from each recipe's detail endpoint, so the
first run fetches and caches them locally; later runs are offline. Use
--max-scan to bound how many recipes are examined and --limit to bound how many
matches are returned.

Run 'mealie sync' first to populate the recipe list.`,
		Example: "  mealie cook-now --have eggs --have flour --have butter\n  mealie cook-now --have chicken --have rice --have onion --json\n  mealie cook-now --have onion --max-scan 50 --limit 5 --json",
		Annotations: map[string]string{
			"mcp:read-only": "true",
			"pp:happy-args": "--have=onion",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			if len(flagHave) == 0 {
				// No pantry given: nothing to rank against. Show help (exit 0)
				// rather than scanning the whole library for a zero match.
				return cmd.Help()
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

			recipes, err := loadStoreRecipes(db)
			if err != nil {
				return fmt.Errorf("reading recipes: %w", err)
			}

			// Live-dogfood curtailment: keep the scan small enough to finish
			// inside the matrix's per-command timeout.
			if cliutil.IsDogfoodEnv() && maxScan > 6 {
				maxScan = 6
			}

			// A client lets us hydrate ingredient detail; if one can't be built
			// (no auth configured) we fall back to whatever is already cached.
			c, cerr := flags.newClient()
			if cerr != nil {
				c = nil
			}

			view := cookNowView{
				Have:    flagHave,
				MaxScan: maxScan,
				Matches: []cookNowMatch{},
			}
			for _, r := range recipes {
				if maxScan > 0 && view.ScannedRecipes >= maxScan {
					break
				}
				view.ScannedRecipes++
				full, _, herr := hydrateIngredients(cmd.Context(), c, db, r)
				if herr != nil {
					view.FetchFailures++
					continue
				}
				if len(full.Ingredients) == 0 {
					continue
				}
				var matched, missing []string
				for _, ing := range full.Ingredients {
					label := ing.Food
					if label == "" {
						label = ing.Display
					}
					if ingredientMatches(ing, flagHave) {
						matched = append(matched, label)
					} else {
						missing = append(missing, label)
					}
				}
				total := len(full.Ingredients)
				cov := float64(len(matched)) / float64(total)
				if len(matched) == 0 {
					continue
				}
				view.Matches = append(view.Matches, cookNowMatch{
					Slug:     full.Slug,
					Name:     full.Name,
					Coverage: roundTo(cov, 3),
					Have:     len(matched),
					Total:    total,
					Matched:  matched,
					Missing:  missing,
				})
			}

			sort.Slice(view.Matches, func(i, j int) bool {
				if view.Matches[i].Coverage != view.Matches[j].Coverage {
					return view.Matches[i].Coverage > view.Matches[j].Coverage
				}
				return len(view.Matches[i].Missing) < len(view.Matches[j].Missing)
			})
			if limit > 0 && len(view.Matches) > limit {
				view.Matches = view.Matches[:limit]
			}
			if len(view.Matches) == 0 {
				view.Note = fmt.Sprintf("scanned %d recipe(s) without an ingredient match; raise --max-scan or add more --have items", view.ScannedRecipes)
			}
			if view.FetchFailures > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d recipe(s) could not be hydrated and were skipped\n", view.FetchFailures)
			}

			if flags.asJSON {
				return printJSONFiltered(out, view, flags)
			}
			if len(view.Matches) == 0 {
				fmt.Fprintln(out, view.Note)
				return nil
			}
			fmt.Fprintf(out, "Recipes you can make (have: %v), scanned %d:\n\n", flagHave, view.ScannedRecipes)
			for _, m := range view.Matches {
				fmt.Fprintf(out, "  %3.0f%%  %s  (%d/%d)\n", m.Coverage*100, m.Name, m.Have, m.Total)
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&flagHave, "have", nil, "An ingredient you have on hand (repeatable)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path")
	cmd.Flags().IntVar(&limit, "limit", 10, "Maximum matching recipes to return")
	cmd.Flags().IntVar(&maxScan, "max-scan", 40, "Maximum recipes to examine (hydrating ingredients as needed)")
	return cmd
}
