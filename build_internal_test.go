package schema

import (
	"testing"

	"github.com/arrangio/core/entity"
	"github.com/arrangio/core/geometry"
	"github.com/arrangio/core/tags"
)

func TestAutoCellSizeAndWorldBounds(t *testing.T) {
	if got := autoCellSize(nil); got != 16 {
		t.Fatalf("empty autoCellSize = %d, want 16", got)
	}
	mk := func(id uint64, size int16, anchor geometry.Point64) *entity.Entity {
		def := entity.NewEntityDef(false, geometry.RotNone, nil, geometry.Box{W: size, H: size, D: size}, nil)
		return entity.NewEntity(def, id, tags.NewMask(), anchor)
	}
	if got := autoCellSize([]*entity.Entity{mk(1, 16, geometry.Point64{})}); got != 16 {
		t.Fatalf("size 16 autoCellSize = %d, want 16", got)
	}
	if got := autoCellSize([]*entity.Entity{mk(1, 50, geometry.Point64{})}); got != 64 {
		t.Fatalf("size 50 autoCellSize = %d, want 64", got)
	}

	minEmpty, maxEmpty, err := resolveWorldBounds(nil, nil, nil, nil, 0)
	if err != nil || minEmpty != (geometry.Point64{X: -1000, Y: -1000, Z: -1000}) || maxEmpty != (geometry.Point64{X: 1000, Y: 1000, Z: 1000}) {
		t.Fatalf("unexpected empty world bounds: min=%v max=%v err=%v", minEmpty, maxEmpty, err)
	}
	e := mk(1, 10, geometry.Point64{X: 100, Y: 200, Z: 300})
	bMin, bMax := e.WorldBounds()
	gotMin, gotMax, err := resolveWorldBounds(nil, nil, []*entity.Entity{e}, nil, 0)
	wantMin := geometry.Point64{X: bMin.X - 200, Y: bMin.Y - 200, Z: bMin.Z - 200}
	wantMax := geometry.Point64{X: bMax.X + 200, Y: bMax.Y + 200, Z: bMax.Z + 200}
	if err != nil || gotMin != wantMin || gotMax != wantMax {
		t.Fatalf("unexpected padded bounds: got=[%v, %v) want=[%v, %v) err=%v", gotMin, gotMax, wantMin, wantMax, err)
	}
}
