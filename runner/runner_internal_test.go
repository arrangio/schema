package runner

import (
	"testing"

	"github.com/arrangio/core/solver"
	"github.com/arrangio/schema"
)

func TestApplyOverrides(t *testing.T) {
	maxIter, workers := 123, 3
	seed := int64(99)
	var fcfg solver.ForceSolverConfig
	applyForceOverrides(&fcfg, schema.StageConfig{MaxIterations: &maxIter, NumWorkers: &workers, Seed: &seed})
	if fcfg.MaxIterations != 123 || fcfg.NumWorkers != 3 || fcfg.Seed != 99 {
		t.Fatalf("unexpected force overrides: %+v", fcfg)
	}

	sh, tp, rt, sw, un := 11, 12, 13, 14, 15
	var lcfg solver.LocalSearchConfig
	err := applyLocalSearchOverrides(&lcfg, schema.StageConfig{
		MoveWeights: &schema.MoveWeightsConfig{Shift: &sh, Teleport: &tp, Rotate: &rt, Swap: &sw, Unplace: &un},
	})
	if err != nil {
		t.Fatalf("applyLocalSearchOverrides: %v", err)
	}
	want := solver.MoveWeights{ShiftWeight: 11, TeleportWeight: 12, RotateWeight: 13, SwapWeight: 14, UnplaceWeight: 15}
	if lcfg.MoveWeights != want {
		t.Fatalf("MoveWeights = %+v, want %+v", lcfg.MoveWeights, want)
	}
}
