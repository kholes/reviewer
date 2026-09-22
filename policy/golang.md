# Go Policy
- Propagate context; request-bound work must support cancellation/deadline.
- Never ignore material errors; preserve error chains where classification is needed.
- Avoid panic/log.Fatal/os.Exit for normal business/library flow.
- Verify goroutine termination, bounds, channels, mutex/atomic/WaitGroup correctness.
- Check nil/zero semantics, pointer/slice aliasing, shared maps/slices.
- Close response bodies/rows/files; stop timers/tickers as needed.
- Prefer repository-configured format/lint tools over style comments.
- Race/leak/deadlock findings require a concrete failure/interleaving scenario.
