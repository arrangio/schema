package schema_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/arrangio/core/director"
	"github.com/arrangio/schema"
)

func TestSchemaTagsMatch(t *testing.T) {
	dtos := []any{
		schema.Document{}, schema.World{}, schema.Defaults{}, schema.Slot{}, schema.Zone{},
		schema.Domain{}, schema.Item{}, schema.Entity{}, schema.Rule{}, schema.MoveWeightsConfig{},
		schema.StageConfig{}, schema.Score{}, schema.PlacedEntity{}, schema.StageReport{}, schema.Solution{},
	}
	for _, sample := range dtos {
		rt := reflect.TypeOf(sample)
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			if !f.IsExported() {
				continue
			}
			jt, yt := f.Tag.Get("json"), f.Tag.Get("yaml")
			if jt == "" || jt != yt {
				t.Errorf("%s.%s: json=%q yaml=%q", rt.Name(), f.Name, jt, yt)
			}
		}
	}
}

func TestFullSceneBuildAndWeights(t *testing.T) {
	var tags strings.Builder
	for i := 0; i < 75; i++ {
		fmt.Fprintf(&tags, "      - t%d\n", i)
	}
	src := `world: { min: [0, 0, 0], max: [1000, 1000, 300], cell_size: 32 }
defaults: { hard_weight: 5, soft_weight: 2 }
slot_groups:
  g: [{ anchor: [10, 10, 0], tags: [s0] }, { anchor: [60, 10, 0], tags: [s1] }]
zones:
  - { name: restricted, anchor: [0, 0, 0], size: [100, 100, 100], tags: [no_go] }
items:
  a:
    size: [20, 20, 20]
    rotation: all
    props: [2.5]
    facings: { front: [0, 1, 0] }
    tags:
` + tags.String() + `  b: { size: [20, 20, 20], tags: [group_b] }
entities:
  - { id: 1, item: a, anchor: [200, 200, 0] }
  - { id: 2, item: b, anchor: [300, 200, 0] }
rules:
  - { type: no_collision, target: "*", obstacle: "*" }
  - { type: separation, target: "#t70", obstacle: b, min_distance: 10 }
  - { type: proximity, target: a, to: b, max_distance: 200, require_closest: true }
  - { type: clearance, target: a, obstacle: b, padding: [5, 5, 0] }
  - { type: alignment, target: a, axis: y, radius: 100 }
  - { type: containment, target: "*", min: [0, 0, 0], max: [1000, 1000, 300] }
  - { type: axis_restriction, target: a, axis: z, op: eq, ref: 0 }
  - { type: orientation, target: a, marker: front, target_vector: [0, 1, 0] }
  - { type: zone_exclusion, target: a, zone: "#no_go" }
  - { type: distance, from: "id:1", to: "id:2", min_dist: 10, max_dist: 300, metric: linf, soft: true }
  - { type: zone_load, target: a, zone: restricted, max_count: 1, prop_index: 0, max_prop: 10, active_zone_penalty: 1, active_weight: 2, soft: true }
  - { type: bbox, target: "*", axes: xyz, mode: sum_spans, max_limit: 500, soft: true }
  - { type: unplaced, target: "*", penalty: 2 }
pipeline: [{ type: local_search, seed: 7, max_iterations: 500, enable_lns: false }]
`
	doc, err := schema.ParseYAML([]byte(src))
	if err != nil {
		t.Fatalf("ParseYAML: %v", err)
	}
	jb, err := schema.MarshalJSON(doc)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	docJ, err := schema.ParseJSON(jb)
	if err != nil {
		t.Fatalf("ParseJSON: %v", err)
	}
	yb, err := schema.MarshalYAML(docJ)
	if err != nil {
		t.Fatalf("MarshalYAML: %v", err)
	}
	docY, err := schema.ParseYAML(yb)
	if err != nil || !reflect.DeepEqual(doc, docJ) || !reflect.DeepEqual(doc, docY) {
		t.Fatalf("round-trip mismatch: err=%v", err)
	}

	built, err := schema.Build(doc)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(built.State.UnaryRules) != 4 || len(built.State.LocalSpatialRules) != 5 {
		t.Fatalf("unexpected rule counts: unary=%d local=%d", len(built.State.UnaryRules), len(built.State.LocalSpatialRules))
	}
	if bit := built.TagBits["t70"]; bit < 64 {
		t.Fatalf("expected dynamic tag t70 >= 64, got %d", bit)
	}
	_ = director.NewScoreDirector(built.State).CalculateTotalScore()

	scoreFor := func(extra string) director.Score {
		t.Helper()
		d, err := schema.ParseYAML([]byte("world: {min: [0,0,0], max: [200,200,200]}\nitems: {b: {size: [20,20,20]}}\nentities: [{id: 1, item: b, anchor: [50,50,0]}, {id: 2, item: b, anchor: [50,50,0]}]\n" + extra))
		if err != nil {
			t.Fatalf("ParseYAML: %v", err)
		}
		b, err := schema.Build(d)
		if err != nil {
			t.Fatalf("Build: %v", err)
		}
		return director.NewScoreDirector(b.State).CalculateTotalScore()
	}
	s1 := scoreFor(`rules: [{type: no_collision}]`)
	s5 := scoreFor(`defaults: {hard_weight: 5}` + "\n" + `rules: [{type: no_collision}]`)
	s20 := scoreFor(`defaults: {hard_weight: 5}` + "\n" + `rules: [{type: no_collision, weight: 20}]`)
	sSoft := scoreFor(`defaults: {soft_weight: 3}` + "\n" + `rules: [{type: no_collision, hard: false}]`)
	if s1.Hard <= 0 || s5.Hard != s1.Hard*5 || s20.Hard != s1.Hard*20 || sSoft.Hard != 0 || sSoft.Soft != s1.Hard*3 {
		t.Fatalf("weight scaling failed: s1=%+v s5=%+v s20=%+v sSoft=%+v", s1, s5, s20, sSoft)
	}
}

func TestLimitsAndErrors(t *testing.T) {
	base, err := schema.ParseYAML([]byte(`world: {min: [0,0,0], max: [200,200,200]}
zones: [{name: z1, anchor: [0,0,0], size: [50,50,50]}, {name: z2, anchor: [60,0,0], size: [20,20,20]}]
slot_groups: {g: [{anchor: [10,10,0]}, {anchor: [40,10,0]}]}
items: {box: {size: [10,10,10]}}
entities: [{id: 1, item: box, count: 4, anchor: [10,10,0]}]
rules: [{type: no_collision}, {type: distance, from: "*", to: "*", min_dist: 5}]
pipeline: [{type: local_search, max_iterations: 500, time_budget_ms: 500}, {type: local_search, max_iterations: 10}]`))
	if err != nil {
		t.Fatalf("ParseYAML: %v", err)
	}
	for _, tc := range []struct {
		name   string
		limits schema.Limits
	}{
		{"MaxEntities", schema.Limits{MaxEntities: 2}},
		{"MaxSlots", schema.Limits{MaxSlots: 1}},
		{"MaxZones", schema.Limits{MaxZones: 1}},
		{"MaxRules", schema.Limits{MaxRules: 1}},
		{"MaxExpandedTerms", schema.Limits{MaxExpandedTerms: 2}},
		{"MaxWorldSpan", schema.Limits{MaxWorldSpan: 100}},
		{"MaxPipelineStages", schema.Limits{MaxPipelineStages: 1}},
	} {
		t.Run("limit_"+tc.name, func(t *testing.T) {
			if _, err := schema.BuildWithLimits(base, tc.limits); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := schema.ParseYAML([]byte("unknown_field: 1\n")); err == nil {
		t.Fatal("expected unknown yaml field error")
	}
	if _, err := schema.ParseJSON([]byte(`{"unknown_field": 1}`)); err == nil {
		t.Fatal("expected unknown json field error")
	}
	exact := schema.Limits{
		MaxEntities: 4, MaxSlots: 2, MaxZones: 2, MaxRules: 2, MaxExpandedTerms: 6,
		MaxWorldSpan: 200, MaxPipelineStages: 2,
	}
	if _, err := schema.BuildWithLimits(base, exact); err != nil {
		t.Fatalf("expected exact boundary limits to pass, got: %v", err)
	}
	for _, tc := range []struct{ name, yaml string }{
		{"box_zero", `items: {b: {size: [0,10,10]}}`},
		{"box_y_zero", `items: {b: {size: [10,0,10]}}`},
		{"box_z_overflow", `items: {b: {size: [10,10,32768]}}`},
		{"facing_overflow_pos", `items: {b: {size: [10,10,10], facings: {f: [0,32768,0]}}}`},
		{"facing_overflow_neg", `items: {b: {size: [10,10,10], facings: {f: [0,-32769,0]}}}`},
		{"domain_mix_slots_box", `slot_groups: {g: [{anchor: [0,0,0]}]}` + "\n" + `items: {b: {size: [10,10,10], domain: {slots: g, min: [0,0,0]}}}` + "\n" + `entities: [{id: 1, item: b}]`},
		{"domain_bad_bounds", `items: {b: {size: [10,10,10], domain: {min: [10,0,0], max: [5,0,0]}}}` + "\n" + `entities: [{id: 1, item: b}]`},
		{"domain_bad_step", `items: {b: {size: [10,10,10], domain: {step: [1,0,1]}}}` + "\n" + `entities: [{id: 1, item: b}]`},
		{"slot_without_slot_domain", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, slot: 0}]`},
		{"static_with_slot", `items: {b: {size: [10,10,10], static: true}}` + "\n" + `entities: [{id: 1, item: b, slot: 0}]`},
		{"count_gt1_with_slot", `slot_groups: {g: [{anchor: [0,0,0]}]}` + "\n" + `items: {b: {size: [10,10,10], domain: {slots: g}}}` + "\n" + `entities: [{id: 1, item: b, count: 2, slot: 0}]`},
		{"world_invalid_bounds", `world: {min: [0,10,0], max: [10,10,10]}`},
		{"dup_id", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 5, item: b, anchor: [0,0,0]}, {id: 5, item: b, anchor: [20,0,0]}]`},
		{"unknown_item", `entities: [{id: 1, item: ghost, anchor: [0,0,0]}]`},
		{"unknown_slot_group", `items: {b: {size: [10,10,10], domain: {slots: missing}}}` + "\n" + `entities: [{id: 1, item: b}]`},
		{"unknown_selector", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: separation, target: "#missing", min_distance: 5}]`},
		{"both_true", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: no_collision, hard: true, soft: true}]`},
		{"both_false", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: no_collision, hard: false, soft: false}]`},
		{"zero_weight", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: no_collision, weight: 0}]`},
		{"rot_out_of_range", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, rotation: 24}]`},
		{"rot_disallowed", `items: {b: {size: [10,10,10], rotation: none}}` + "\n" + `entities: [{id: 1, item: b, rotation: 1}]`},
		{"neg_separation", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: separation, target: "*", min_distance: -1}]`},
		{"neg_proximity", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: proximity, target: "*", to: "*", max_distance: -1}]`},
		{"neg_clearance", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: clearance, target: "*", padding: [-1,0,0]}]`},
		{"neg_alignment", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: alignment, target: "*", axis: x, radius: -1}]`},
		{"bad_containment", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: containment, target: "*", min: [10,0,0], max: [5,10,10]}]`},
		{"bad_distance_bounds", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: distance, from: "*", to: "*", min_dist: 50, max_dist: 10}]`},
		{"bad_zone_load_counts", `zones: [{name: z, size: [10,10,10]}]` + "\n" + `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: zone_load, target: "*", zone: z, min_count: 5, max_count: 2}]`},
		{"neg_bbox_limit", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: bbox, target: "*", max_limit: -1}]`},
		{"neg_unplaced_penalty", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: unplaced, penalty: -1}]`},
		{"prop_nan", `items: {b: {size: [10,10,10], props: [.nan]}}`},
		{"prop_inf", `items: {b: {size: [10,10,10], props: [.inf]}}`},
		{"neg_count", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, count: -1}]`},
		{"id_overflow", `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 18446744073709551615, item: b, count: 2}]`},
		{"domain_mix_slots_max", `slot_groups: {g: [{anchor: [0,0,0]}]}` + "\n" + `items: {b: {size: [10,10,10], domain: {slots: g, max: [10,0,0]}}}` + "\n" + `entities: [{id: 1, item: b}]`},
		{"domain_mix_slots_step", `slot_groups: {g: [{anchor: [0,0,0]}]}` + "\n" + `items: {b: {size: [10,10,10], domain: {slots: g, step: [1,1,1]}}}` + "\n" + `entities: [{id: 1, item: b}]`},
		{"zone_load_prop_no_index", `zones: [{name: z, size: [10,10,10]}]` + "\n" + `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [0,0,0]}]` + "\n" + `rules: [{type: zone_load, target: "*", zone: z, max_prop: 5}]`},
	} {
		t.Run("err_"+tc.name, func(t *testing.T) {
			doc, err := schema.ParseYAML([]byte(tc.yaml))
			if err != nil {
				t.Fatalf("unexpected parse error: %v", err)
			}
			if _, err := schema.Build(doc); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
	t.Run("err_world_span_y", func(t *testing.T) {
		doc, _ := schema.ParseYAML([]byte(`world: {min: [0,0,0], max: [10,500,10]}`))
		if _, err := schema.BuildWithLimits(doc, schema.Limits{MaxWorldSpan: 100}); err == nil {
			t.Fatal("expected MaxWorldSpan error on Y axis")
		}
	})
	t.Run("err_world_span_overflow", func(t *testing.T) {
		doc, _ := schema.ParseYAML([]byte(`world: {min: [-9000000000000000000,0,0], max: [9000000000000000000,10,10]}`))
		if _, err := schema.BuildWithLimits(doc, schema.Limits{MaxWorldSpan: 100}); err == nil {
			t.Fatal("expected MaxWorldSpan overflow error")
		}
	})
}

func TestAutoWorldDomainBoxStaticAndAutoIDs(t *testing.T) {
	doc, err := schema.ParseYAML([]byte(`
zones:
  - {id: 1, name: z0, anchor: [0,0,0], size: [20,20,20]}
  - {name: z1, anchor: [30,0,0], size: [10,10,10]}
items:
  wall: {size: [1,32767,1], static: true}
  desk: {size: [50,50,50], rotation: all, domain: {min: [0,0,0], max: [100,100,0], step: [5,5,1]}}
entities:
  - {id: 1, item: desk, anchor: [20,20,0], rotation: 23}
  - {item: wall, anchor: [0,0,0]}
`))
	if err != nil {
		t.Fatalf("ParseYAML: %v", err)
	}
	built, err := schema.BuildWithLimits(doc, schema.DefaultWebLimits())
	if err != nil {
		t.Fatalf("BuildWithLimits: %v", err)
	}
	if len(built.State.AllEntities) != 2 || len(built.State.Entities) != 1 {
		t.Fatalf("expected 2 total and 1 movable entity, got %d / %d", len(built.State.AllEntities), len(built.State.Entities))
	}
	if built.State.AllEntities[0].ID != 1 || built.State.AllEntities[1].ID != 2 {
		t.Fatalf("expected auto entity ID to skip 1 and assign 2, got %d, %d", built.State.AllEntities[0].ID, built.State.AllEntities[1].ID)
	}
	if built.State.Zones[0].ID != 1 || built.State.Zones[1].ID != 2 {
		t.Fatalf("expected auto zone ID to skip 1 and assign 2, got %d, %d", built.State.Zones[0].ID, built.State.Zones[1].ID)
	}
	dom := built.State.Domains[0]
	if dom.Kind != director.DomainBox || dom.Min.X != 0 || dom.Max.X != 100 || dom.Max.Z != 0 || dom.Step.X != 5 || dom.Step.Y != 5 || dom.Step.Z != 1 {
		t.Fatalf("unexpected explicit DomainBox: %+v", dom)
	}
	if schema.Export(built.State, director.Score{Hard: 1}, 0, nil).Feasible {
		t.Fatal("expected Feasible=false when Hard > 0")
	}
	sol := schema.Export(built.State, director.Score{}, 0, nil)
	if !sol.Feasible || sol.Entities[1].Slot != director.NoSlot {
		t.Fatalf("unexpected export result: feasible=%v staticSlot=%d", sol.Feasible, sol.Entities[1].Slot)
	}
	if emptyBuilt, err := schema.Build(&schema.Document{}); err != nil || emptyBuilt.State == nil {
		t.Fatalf("expected empty document to build with default bounds, err=%v", err)
	}
}
