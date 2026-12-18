package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReviewRejectsMissingExplicitConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.yaml")
	err := newRootCommand(nil).Run(context.Background(), []string{"ast-metrics", "review", "--config", path})
	require.ErrorContains(t, err, "--config")
	require.ErrorContains(t, err, "missing.yaml")
}
