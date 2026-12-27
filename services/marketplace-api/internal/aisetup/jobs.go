package aisetup

import (
	"context"
	"errors"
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

// LocalJobsAllowed refuses LocalJobs on Lambda: a goroutine there freezes once the response
// is sent (see pkg/bgwork), so every run would sit in "reading" until retention fails it.
// shortcut: until the SQS consumer exists, AI setup runs only in a long-lived process.
func LocalJobsAllowed(getenv func(string) string) error {
	if getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		return errors.New("aisetup: AI setup needs the stage queue on Lambda; it is not built yet")
	}
	return nil
}
