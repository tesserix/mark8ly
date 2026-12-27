package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/mark8ly/onboard"
)

const maxIssuesShown = 25

func printIssues(w io.Writer, issues []onboard.Issue, label string) {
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

func loadPlan(file, images string) (*onboard.Plan, error) {
	if file == "" {
		return nil, fail("usage", "use mark8ly onboard check --file WORKBOOK.xlsx [--images DIR]", 2)
	}
	if images != "" {
		if info, err := os.Stat(images); err != nil || !info.IsDir() {
			return nil, fail("usage", "--images must be the images folder", 2)
		}
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, fail("usage", "--file must be an .xlsx workbook", 2)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, fail("usage", "--file must be an .xlsx workbook", 2)
	}
	wb, err := onboard.OpenWorkbook(f, info.Size())
	var oe *onboard.Error
	if errors.As(err, &oe) {
		return nil, fail(oe.Code, oe.Message, 2)
	} else if err != nil {
		return nil, err
	}
	return onboard.BuildPlan(wb), nil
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
		imagesFS := os.DirFS(images)
		for _, p := range plan.Products {
			if len(onboard.ProductImageFiles(imagesFS, p.Code)) > 0 {
				withImages++
			}
		}
	}
	result := map[string]any{"valid": true, "counts": plan.Counts(), "warnings": plan.Warnings, "policy": plan.Policy != ""}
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
	var imagesFS fs.FS
	if images != "" {
		abs, _ := filepath.Abs(images)
		imagesFS = os.DirFS(abs)
	}
	caller := &httpCaller{c: c, s: s, base: "/api/cli/stores/" + url.PathEscape(s.Store.ID) + "/"}
	r := onboard.Apply(ctx, caller, plan, onboard.Options{Images: imagesFS, DryRun: dry})
	report := map[string]any{"store_id": s.Store.ID, "dry_run": r.DryRun, "steps": r.Steps, "failed": r.Failed, "warnings": r.Warnings}
	if r.Failed > 0 {
		raw, _ := json.MarshalIndent(report, "", "  ")
		_, _ = out.Write(append(raw, '\n'))
		return nil, fail("partial_failure", fmt.Sprintf("%d item(s) failed; run the same command again to retry only what is missing", r.Failed), 1)
	}
	return report, nil
}
