package aisetup

import (
	"context"
	"log/slog"
	"time"
)

// LocalJobs runs each stage in a goroutine of this process. Used locally and
// in tests; deployed stages use a queue so a stage survives the HTTP request.
type LocalJobs struct {
	Runner *Runner
	Log    *slog.Logger
	// Wait, when set, receives each finished stage (tests).
	Wait chan string
}

func (j *LocalJobs) Enqueue(_ context.Context, stage, id string) error {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := j.Runner.Run(ctx, stage, id); err != nil {
			j.Log.Error("aisetup: stage failed", "stage", stage, "request_id", id, "err", err)
		}
		if j.Wait != nil {
			j.Wait <- stage
		}
	}()
	return nil
}
