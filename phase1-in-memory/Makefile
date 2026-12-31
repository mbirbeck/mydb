.PHONY: test bench

# Run all the tests. The concurrency tests need -race to catch locking mistakes.
test:
	go test -race ./...

# Run the benchmark, without the tests or -race, which would slow it down.
bench:
	go test -run '^$$' -bench . -cpu 1,4,8 .
