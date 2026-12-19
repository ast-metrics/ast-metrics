package scm

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// checkouts are the temporary worktrees this process has open. The lock is held
// while git creates one, so that an interruption waits for it and removes it.
var checkouts = struct {
	sync.Mutex
	open        map[string]*GitRepository
	interrupted bool
}{open: map[string]*GitRepository{}}

// RemoveWorktreesOnInterrupt removes the temporary worktrees before an
// interruption ends the process. Otherwise git keeps listing them in the
// user's repository. A closed pipe counts as one: "review | head" ends that way.
// The function it returns restores the default behavior.
func RemoveWorktreesOnInterrupt() func() {
	signals := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGPIPE)
	go func() {
		select {
		case <-signals:
			removeCheckouts()
			os.Exit(130)
		case <-done:
		}
	}()
	return sync.OnceFunc(func() {
		signal.Stop(signals)
		close(done)
	})
}

func removeCheckouts() {
	checkouts.Lock()
	defer checkouts.Unlock()
	checkouts.interrupted = true
	for dir, repository := range checkouts.open {
		_ = repository.RemoveWorktree(dir)
	}
}
