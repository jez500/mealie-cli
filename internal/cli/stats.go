// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Novel feature: library analytics computed over the whole local mirror.
// Hand-authored. See research.json novel_features ("Library analytics").

package cli

import (
	"fmt"
	"sort"

	"github.com/jez500/mealie-cli/internal/store"

	"github.com/spf13/cobra"
)

type statsView struct {
	Recipes         int          `json:"recipes"`
	Rated           int          `json:"rated"`
	AverageRating   float64      `json:"average_rating"`
	MissingTags     int          `json:"missing_tags"`
	MissingCategory int          `json:"missing_category"`
	MissingImage    int          `json:"missing_image"`
	DistinctTags    int          `json:"distinct_tags"`
	DistinctCats    int          `json:"distinct_categories"`
	TopTags         []labelCount `json:"top_tags"`
	TopCategories   []labelCount `json:"top_categories"`
}

type labelCount struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

func topLabelCounts(counts map[string]int, limit int) []labelCount {
	out := make([]labelCount, 0, len(counts))
	for k, v := range counts {
		out = append(out, labelCount{Label: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Label < out[j].Label
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func newNovelStatsCmd(flags *rootFlags) *cobra.Command {
	var dbPath string
	var topN int

	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Counts, top tags/categories/foods, average rating, and missing-metadata coverage across your whole library.",
		Long: `Summarize the entire synced recipe library in one local query: total recipes,
how many are rated and the average rating, how many are missing tags, a
category, or an image, and the most-used tags and categories.

Reads the local mirror only; run 'mealie sync' first.`,
		Example:     "  mealie stats\n  mealie stats --json\n  mealie stats --top 5 --json",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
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

			view := statsView{
				TopTags:       []labelCount{},
				TopCategories: []labelCount{},
			}
			view.Recipes = len(recipes)
			tagCounts := map[string]int{}
			catCounts := map[string]int{}
			var ratingSum float64
			for _, r := range recipes {
				if len(r.Tags) == 0 {
					view.MissingTags++
				}
				if len(r.Categories) == 0 {
					view.MissingCategory++
				}
				if !r.HasImage {
					view.MissingImage++
				}
				if r.Rating != nil && *r.Rating > 0 {
					view.Rated++
					ratingSum += *r.Rating
				}
				for _, t := range r.Tags {
					tagCounts[t]++
				}
				for _, c := range r.Categories {
					catCounts[c]++
				}
			}
			if view.Rated > 0 {
				view.AverageRating = roundTo(ratingSum/float64(view.Rated), 2)
			}
			view.DistinctTags = len(tagCounts)
			view.DistinctCats = len(catCounts)
			view.TopTags = topLabelCounts(tagCounts, topN)
			view.TopCategories = topLabelCounts(catCounts, topN)

			if flags.asJSON {
				return printJSONFiltered(out, view, flags)
			}

			fmt.Fprintf(out, "Recipes:             %d\n", view.Recipes)
			fmt.Fprintf(out, "Rated:               %d (avg %.2f)\n", view.Rated, view.AverageRating)
			fmt.Fprintf(out, "Missing tags:        %d\n", view.MissingTags)
			fmt.Fprintf(out, "Missing category:    %d\n", view.MissingCategory)
			fmt.Fprintf(out, "Missing image:       %d\n", view.MissingImage)
			fmt.Fprintf(out, "Distinct tags:       %d\n", view.DistinctTags)
			fmt.Fprintf(out, "Distinct categories: %d\n", view.DistinctCats)
			if len(view.TopTags) > 0 {
				fmt.Fprintln(out, "\nTop tags:")
				for _, lc := range view.TopTags {
					fmt.Fprintf(out, "  %3d  %s\n", lc.Count, lc.Label)
				}
			}
			if len(view.TopCategories) > 0 {
				fmt.Fprintln(out, "\nTop categories:")
				for _, lc := range view.TopCategories {
					fmt.Fprintf(out, "  %3d  %s\n", lc.Count, lc.Label)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path")
	cmd.Flags().IntVar(&topN, "top", 10, "How many top tags/categories to show")
	return cmd
}

func roundTo(v float64, places int) float64 {
	p := 1.0
	for i := 0; i < places; i++ {
		p *= 10
	}
	return float64(int64(v*p+0.5)) / p
}
