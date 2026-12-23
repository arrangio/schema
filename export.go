package schema

import (
	"time"

	"github.com/arrangio/core/director"
)

// `Export` converts `state` and `score` into a serializable `Solution`
func Export(state *director.State, score director.Score, duration time.Duration, stages []StageReport) *Solution {
	entities := make([]PlacedEntity, len(state.AllEntities))
	for i, e := range state.AllEntities {
		slot := int32(director.NoSlot)
		if i < len(state.Entities) {
			slot = state.SlotOf(i)
		}
		entities[i] = PlacedEntity{
			ID:       e.ID,
			Anchor:   Vec3{e.State.Anchor.X, e.State.Anchor.Y, e.State.Anchor.Z},
			Rotation: e.State.Rotation,
			Slot:     slot,
			Placed:   e.State.Placed,
		}
	}
	return &Solution{
		Feasible:   score.Hard == 0,
		Score:      Score{Hard: score.Hard, Soft: score.Soft},
		DurationMs: float64(duration.Microseconds()) / 1000.0,
		Entities:   entities,
		Stages:     stages,
	}
}
