package host

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func Test_WithContext_killsSubprocesses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	// the nested process holds on to the output if not killed
	_, err := New().WithContext(ctx).RunOutput("sh", "-c", "sleep 30; true")
	if err == nil || !strings.Contains(err.Error(), context.DeadlineExceeded.Error()) {
		t.Errorf("RunOutput() error = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Errorf("command took %v to terminate", elapsed)
	}

	err = New().WithContext(ctx).Run("true")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Run() error = %v, want deadline exceeded", err)
	}
}
