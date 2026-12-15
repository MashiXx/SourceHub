// Package bench holds opt-in performance measurements of the Git and SVN
// backends on generated large repositories (see docs/perf.md).
//
// Nothing here runs during a normal `go test ./...`: every test and benchmark
// skips unless SOURCEHUB_BENCH=1 is set (and -short is not given), because
// building the fixtures takes about a minute and several hundred MB of disk.
//
//	$env:SOURCEHUB_BENCH=1; go test ./internal/bench -run TestPerfReport -v -timeout 30m
//	$env:SOURCEHUB_BENCH=1; go test ./internal/bench -run XXX -bench . -benchtime 5x
package bench
