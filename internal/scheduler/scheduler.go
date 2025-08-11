package scheduler

import (
	"context"
	"log"

	"github.com/robfig/cron/v3"
)

type Job func(ctx context.Context) error

func Start(ctx context.Context, spec string, job Job) (*cron.Cron, error) {
	c := cron.New()
	_, err := c.AddFunc(spec, func() {
		if err := job(ctx); err != nil {
			log.Printf("[scheduler] job error: %v", err)
		}
	})
	if err != nil { return nil, err }
	c.Start()
	return c, nil
}
