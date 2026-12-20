package command

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
)

const maxIssuesShown = 25

func countsOf(p *onboardPlan) map[string]int {
	variants := 0
	for _, pr := range p.Products {
		variants += len(pr.Variants)
	}
	return map[string]int{"categories": len(p.Categories), "products": len(p.Products), "variants": variants, "warehouses": len(p.Warehouses),
		"stock_rows": len(p.Stock), "discounts": len(p.Discounts), "storefront_settings": len(p.Storefront)}
}

func printIssues(w io.Writer, issues []issue, label string) {
	for i, it := range issues {
		if i == maxIssuesShown {
			_, _ = fmt.Fprintf(w, "  ... and %d more\n", len(issues)-maxIssuesShown)
			break
		}
		where := it.Sheet
		if it.Row > 0 {
			where += fmt.Sprintf(" row %d", it.Row)
		}
		_, _ = fmt.Fprintf(w, "  %s %s: %s\n", label, where, it.Message)
	}
}

func loadPlan(file, images string) (*onboardPlan, error) {
	if file == "" {
		return nil, fail("usage", "use mark8ly onboard check --file WORKBOOK.xlsx [--images DIR]", 2)
	}
	if images != "" {
		if info, err := os.Stat(images); err != nil || !info.IsDir() {
			return nil, fail("usage", "--images must be the images folder", 2)
		}
	}
	wb, err := loadWorkbook(file)
	if err != nil {
		return nil, err
	}
	return buildPlan(wb), nil
}

// onboardCheck validates a workbook offline; it needs no login.
func onboardCheck(file, images string, out io.Writer) (any, error) {
	plan, err := loadPlan(file, images)
	if err != nil {
		return nil, err
	}
	if len(plan.Issues) > 0 {
		printIssues(out, plan.Issues, "problem")
		return nil, fail("invalid_workbook", fmt.Sprintf("%d problem(s) found in the workbook; fix them and run the check again", len(plan.Issues)), 2)
	}
	withImages := 0
	if images != "" {
		for _, p := range plan.Products {
			if len(productImageFiles(images, p.Code)) > 0 {
				withImages++
			}
		}
	}
	result := map[string]any{"valid": true, "counts": countsOf(plan), "warnings": plan.Warnings, "policy": plan.Policy != ""}
	if images != "" {
		result["products_with_images"] = withImages
	}
	return result, nil
}

// onboardApply creates what the workbook describes in the signed-in store; re-running it skips what already exists.
func onboardApply(ctx context.Context, c *client, s session, file, images string, dry bool, out io.Writer) (any, error) {
	plan, err := loadPlan(file, images)
	if err != nil {
		return nil, err
	}
	if len(plan.Issues) > 0 {
		printIssues(out, plan.Issues, "problem")
		return nil, fail("invalid_workbook", fmt.Sprintf("%d problem(s) found in the workbook; nothing was changed", len(plan.Issues)), 2)
	}
	if images != "" {
		images, _ = filepath.Abs(images)
	}
	a := &applier{ctx: ctx, c: c, base: "/api/cli/stores/" + url.PathEscape(s.Store.ID) + "/", images: images, dry: dry, plan: plan, store: s, tenant: s.Identity.TenantID}
	report, failures := a.run()
	if failures > 0 {
		raw, _ := json.MarshalIndent(report, "", "  ")
		_, _ = out.Write(append(raw, '\n'))
		return nil, fail("partial_failure", fmt.Sprintf("%d item(s) failed; run the same command again to retry only what is missing", failures), 1)
	}
	return report, nil
}
