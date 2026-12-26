//go:build race

package tsxbuild

func workerEnv() []string { return []string{"GORACE=atexit_sleep_ms=0"} }
