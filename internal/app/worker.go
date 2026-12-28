package app

import (
	"context"
	"time"
)

func worker(ctx context.Context, id int, jobs <-chan DomainLookupJob, results chan<- DomainLookupResult) {
	for {
		select {
		case job, ok := <-jobs:
			if !ok {
				return
			}

			result := lookupDomain(job.Domain)
			results <- result
			time.Sleep(delayDuration(job.Delay))

		case <-ctx.Done():
			return
		}
	}
}

// delayDuration converts the configured delay (in milliseconds) to a time.Duration
func delayDuration(ms int64) time.Duration {
	return time.Duration(ms) * time.Millisecond
}
