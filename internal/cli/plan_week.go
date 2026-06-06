// Copyright 2026 Jeremy and contributors. Licensed under Apache-2.0. See LICENSE.
//
// Novel feature: an at-a-glance week view of the meal plan from the local
// mirror, including empty days. Hand-authored. See research.json novel_features.

package cli

import (
	"fmt"

	"github.com/jez500/mealie-cli/internal/store"

	"github.com/spf13/cobra"
)

type planDay struct {
	Date    string          `json:"date"`
	Weekday string          `json:"weekday"`
	Entries []mealPlanEntry `json:"entries"`
}

type planWeekView struct {
	From  string    `json:"from"`
	Days  int       `json:"days"`
	Total int       `json:"total_entries"`
	Plan  []planDay `json:"plan"`
}

func newNovelPlanWeekCmd(flags *rootFlags) *cobra.Command {
	var days int
	var fromFlag string
	var dbPath string

	cmd := &cobra.Command{
		Use:   "week",
		Short: "Show the upcoming week of planned meals from the local mirror, including empty days.",
		Long: `Render the meal plan over a date window as one row per day, including days
with no planned meals, so you can see the whole week at a glance.

Defaults to the next 7 days starting today. Use --from to view a different
week and --days to change the window length.

Reads the local mirror only; run 'mealie sync' first.`,
		Example:     "  mealie plan week\n  mealie plan week --days 7 --json\n  mealie plan week --from 2026-02-15 --days 7",
		Annotations: map[string]string{"mcp:read-only": "true"},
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
			byDate := map[string][]mealPlanEntry{}
			for _, e := range entries {
				byDate[e.Date] = append(byDate[e.Date], e)
			}

			view := planWeekView{
				From:  from.Format(planDateLayout),
				Days:  days,
				Total: len(entries),
				Plan:  make([]planDay, 0, days),
			}
			for i := 0; i < days; i++ {
				d := from.AddDate(0, 0, i)
				key := d.Format(planDateLayout)
				view.Plan = append(view.Plan, planDay{
					Date:    key,
					Weekday: d.Format("Mon"),
					Entries: appendOrEmpty(byDate[key]),
				})
			}

			if flags.asJSON {
				return printJSONFiltered(out, view, flags)
			}
			fmt.Fprintf(out, "Meal plan: %s for %d day(s), %d entr%s\n\n",
				view.From, view.Days, view.Total, plural(view.Total, "y", "ies"))
			for _, pd := range view.Plan {
				fmt.Fprintf(out, "%s %s\n", pd.Weekday, pd.Date)
				if len(pd.Entries) == 0 {
					fmt.Fprintln(out, "    (nothing planned)")
					continue
				}
				for _, e := range pd.Entries {
					et := e.EntryType
					if et == "" {
						et = "meal"
					}
					fmt.Fprintf(out, "    %-9s %s\n", et+":", e.label())
				}
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 7, "Number of days in the window")
	cmd.Flags().StringVar(&fromFlag, "from", "", "Start date YYYY-MM-DD (default today)")
	cmd.Flags().StringVar(&dbPath, "db", "", "Database path")
	return cmd
}

func appendOrEmpty(e []mealPlanEntry) []mealPlanEntry {
	if e == nil {
		return []mealPlanEntry{}
	}
	return e
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
