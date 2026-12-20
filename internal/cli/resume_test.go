package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/abhi-vmlinuz/ship/internal/pipeline"
)

func TestPublishOnlySkipsBuild(t *testing.T) {
	var ran []string
	steps := []pipeline.Step{
		{Name: "build", Run: func(context.Context, *pipeline.Context) error { ran = append(ran, "build"); return nil }},
		{Name: "publish", Run: func(context.Context, *pipeline.Context) error { ran = append(ran, "publish"); return nil }},
	}
	got := pipeline.SelectSteps(steps, []string{"publish"})
	for _, s := range got {
		s.Run(context.Background(), &pipeline.Context{})
	}
	if strings.Join(ran, ",") != "publish" {
		t.Fatalf("ran = %v", ran)
	}
}
