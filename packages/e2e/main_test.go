//go:build e2e

package e2e_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"backuperrr/e2e/harness"
)

const stackStartTimeout = 5 * time.Minute

//nolint:gochecknoglobals // TestMain starts the one stack every test shares.
var stack *harness.Stack

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), stackStartTimeout)
	defer cancel()
	var err error
	stack, err = harness.StartStack(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "start stack:", err)
		if stack != nil && stack.Controller != nil {
			fmt.Fprintln(os.Stderr, stack.Diagnostics(context.Background()))
		}
		stack.Close(context.Background())
		return 1
	}
	defer stack.Close(context.Background())
	return m.Run()
}
