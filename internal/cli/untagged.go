// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Novel feature: list recipes missing a category, tag, or image so the library
// can be tidied. Hand-authored. See research.json novel_features.

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jez500/mealie-cli/internal/store"

	"github.com/spf13/cobra"
)

type untaggedRow struct {
	Slug    string   `json:"slug"`
	Name    string   `json:"name"`
	Tags    []string `json:"tags"`
	Categories []string `json:"categories"`
	HasImage bool    `json:"has_image"`
}

type untaggedView struct {
	Missing string        `json:"missing"`
	Count   int           `json:"count"`
	Total   int           `json:"total"`
	Items   []untaggedRow `json:"items"`
}

func newNovelUntaggedCmd(flags *rootFlags) *cobra.Command {
	var flagMissing string
	var dbPath string
	var limit int

	cmd := &cobra.Command{
		Use:   "untagged",
		Short: "Find recipes missing a category, tag, or image so you can tidy your library.",
		Long: `Scan the local mirror for recipes that are missing a chosen piece of metadata.

Use --missing to choose what to look for:
  tag       recipes with no tags (default)
  category  recipes with no category
  image     recipes with no image

Reads the local mirror only; run 'mealie sync' first. Pair with the
bulk tag/categorize commands to fix the gaps.`,
		Example:     "  mealie untagged --missing tag\n  mealie untagged --missing category --json\n  mealie untagged --missing image --limit 50 --json",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return nil
			}
			missing := strings.ToLower(strings.TrimSpace(flagMissing))
			if missing == "" {
				missing = "tag"
			}
			switch missing {
			case "tag", "tags", "category", "categories", "image":
			default:
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--missing must be one of: tag, category, image"))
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

			view := untaggedView{Missing: missing, Total: len(recipes), Items: []untaggedRow{}}
			for _, r := range recipes {
				var hit bool
				switch missing {
				case "tag", "tags":
					hit = len(r.Tags) == 0
				case "category", "categories":
					hit = len(r.Categories) == 0
				case "image":
					hit = !r.HasImage
				}
				if !hit {
					continue
				}
				view.Items = append(view.Items, untaggedRow{
					Slug:       r.Slug,
					Name:       r.Name,
					Tags:       r.Tags,
					Categories: r.Categories,
					HasImage:   r.HasImage,
				})
			}
			sort.Slice(view.Items, func(i, j int) bool { return view.Items[i].Name < view.Items[j].Name })
			view.Count = len(view.Items)
			if limit > 0 && len(view.Items) > limit {
				view.Items = view.Items[:limit]
			}

			if flags.asJSON {
				return printJSONFiltered(out, view, flags)
			}
			fmt.Fprintf(out, "%d of %d recipes missing %s\n", view.Count, view.Total, missing)
			for _, it := range view.Items {
				fmt.Fprintf(out, "  %s\t(%s)\n", it.Name, it.Slug)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&flagMissing, "missing", "tag", "What to look for: tag, category, or image")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum rows to return (0 = all)")
	return cmd
}
