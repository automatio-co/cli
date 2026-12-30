package cli

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/automatio-co/cli/internal/api"
)

// progress is one line on a terminal that shows the task is alive. Without a
// terminal it shows nothing, so that logs stay short.
type progress struct {
	spent atomic.Uint64
	done  chan struct{}
	gone  sync.WaitGroup
}

func (a *app) progress(start time.Time) *progress {
	p := &progress{done: make(chan struct{})}
	if a.quiet || !a.errTTY {
		return p
	}
	p.gone.Add(1)
	go func() {
		defer p.gone.Done()
		frames := []rune(`|/-\`)
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for i := 0; ; i++ {
			select {
			case <-p.done:
				_, _ = fmt.Fprint(a.err, "\r\x1b[K")
				return
			case <-tick.C:
				_, _ = fmt.Fprintf(a.err, "\r\x1b[K%c Working, %s, %s so far (Ctrl+C stops waiting, not the task)", frames[i%len(frames)],
					duration(time.Since(start)), credits(math.Float64frombits(p.spent.Load())))
			}
		}
	}()
	return p
}

func (p *progress) update(task *api.Task) { p.spent.Store(math.Float64bits(task.CreditsSpent)) }

func (p *progress) stop() {
	close(p.done)
	p.gone.Wait()
}
