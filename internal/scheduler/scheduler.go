package scheduler

import (
	"context"
	"fmt"
	"sync"

	"github.com/tsurai/agentic-framework/internal/plan"
)

type TaskFunc func(ctx context.Context, task *plan.Task) error

type Scheduler struct {
	maxWorkers int
}

func New(maxWorkers int) *Scheduler {
	if maxWorkers <= 0 {
		maxWorkers = 1
	}
	return &Scheduler{maxWorkers: maxWorkers}
}

type taskStatus int

const (
	tsPending taskStatus = iota
	tsRunning
	tsDone
	tsFailed
)

type state struct {
	st  taskStatus
	err error
}

func (s *Scheduler) Run(ctx context.Context, p *plan.Plan, fn TaskFunc) error {
	states := make(map[string]*state, len(p.Tasks))
	for _, t := range p.Tasks {
		states[t.ID] = &state{st: tsPending}
	}

	inFlightFiles := make(map[string]string)
	var (
		mu            sync.Mutex
		cond          = sync.NewCond(&mu)
		errs          []error
		activeWorkers int
		finishedCount int
	)

	canRun := func(t *plan.Task) bool {
		if states[t.ID].st != tsPending {
			return false
		}
		for _, dep := range t.Dependencies {
			switch states[dep].st {
			case tsFailed:
				return false
			case tsDone:
			default:
				return false
			}
		}
		for _, f := range t.Files {
			if _, busy := inFlightFiles[f]; busy {
				return false
			}
		}
		return true
	}

	propagateFailures := func() {
		changed := true
		for changed {
			changed = false
			for _, t := range p.Tasks {
				if states[t.ID].st != tsPending {
					continue
				}
				for _, dep := range t.Dependencies {
					if states[dep].st == tsFailed {
						states[t.ID].st = tsFailed
						states[t.ID].err = fmt.Errorf("skipped: dependency %q failed", dep)
						errs = append(errs, fmt.Errorf("task %q skipped because dependency %q failed", t.ID, dep))
						finishedCount++
						changed = true
						break
					}
				}
			}
		}
	}

	mu.Lock()
	for finishedCount < len(p.Tasks) {
		if ctx.Err() != nil {
			mu.Unlock()
			return ctx.Err()
		}

		dispatched := 0
		for _, t := range p.Tasks {
			if activeWorkers >= s.maxWorkers {
				break
			}
			if !canRun(t) {
				continue
			}

			states[t.ID].st = tsRunning
			activeWorkers++
			for _, f := range t.Files {
				inFlightFiles[f] = t.ID
			}
			dispatched++

			t := t
			go func() {
				err := fn(ctx, t)

				mu.Lock()
				activeWorkers--
				finishedCount++
				for _, f := range t.Files {
					if inFlightFiles[f] == t.ID {
						delete(inFlightFiles, f)
					}
				}
				if err != nil {
					states[t.ID].st = tsFailed
					states[t.ID].err = err
					errs = append(errs, fmt.Errorf("task %q: %w", t.ID, err))
					propagateFailures()
				} else {
					states[t.ID].st = tsDone
				}
				cond.Broadcast()
				mu.Unlock()
			}()
		}

		if finishedCount >= len(p.Tasks) {
			break
		}

		if dispatched == 0 && activeWorkers == 0 {
			propagateFailures()
			if finishedCount < len(p.Tasks) {
				pending := 0
				for _, st := range states {
					if st.st == tsPending {
						pending++
					}
				}
				mu.Unlock()
				return fmt.Errorf("scheduler deadlock: %d task(s) stuck (circular dependency?)", pending)
			}
			break
		}

		cond.Wait()
	}
	mu.Unlock()

	if len(errs) > 0 {
		return fmt.Errorf("%d task(s) failed; first error: %w", len(errs), errs[0])
	}
	return nil
}
