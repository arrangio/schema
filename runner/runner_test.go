package runner_test

import (
	"testing"
	"time"

	"github.com/arrangio/core/director"
	"github.com/arrangio/schema"
	"github.com/arrangio/schema/runner"
)

func TestSolvePipelines(t *testing.T) {
	t.Run("3d force then local_search", func(t *testing.T) {
		doc, err := schema.ParseYAML([]byte(`
world: { min: [0, 0, 0], max: [500, 500, 200] }
defaults: { hard_weight: 10 }
items:
  b1: { size: [20, 20, 20], rotation: all, tags: [cargo] }
  b2: { size: [30, 30, 30], rotation: all, tags: [cargo] }
entities:
  - { id: 1, item: b1, anchor: [250, 250, 50] }
  - { id: 2, item: b2, anchor: [250, 250, 50] }
rules:
  - { type: no_collision, target: "*", obstacle: "*" }
  - { type: separation, target: b1, obstacle: b2, min_distance: 10 }
  - { type: containment, target: "#cargo", min: [0, 0, 0], max: [500, 500, 200] }
pipeline:
  - { type: force, seed: 42, max_iterations: 80 }
  - { type: local_search, seed: 42, max_iterations: 20000, time_budget_ms: 2000, mode: adaptive, enable_lns: true, move_weights: { shift: 40, teleport: 15, rotate: 15, swap: 25, unplace: 0 } }
`))
		if err != nil {
			t.Fatalf("ParseYAML: %v", err)
		}
		sol, err := runner.Solve(doc)
		if err != nil || !sol.Feasible || len(sol.Stages) != 2 || sol.Stages[0].Type != "force" || sol.Stages[1].Type != "local_search" {
			t.Fatalf("unexpected 3d solve result: err=%v sol=%+v", err, sol)
		}
	})

	t.Run("2d slots json", func(t *testing.T) {
		doc, err := schema.ParseJSON([]byte(`{
  "world": {"min":[0,0,0],"max":[500,300,50]},
  "slot_groups": {"seats":[{"anchor":[50,50,0],"tags":["front"]},{"anchor":[150,50,0],"tags":["front"]},{"anchor":[50,200,0],"tags":["back"]},{"anchor":[150,200,0],"tags":["back"]}]},
  "zones": [{"name":"fz","anchor":[0,0,0],"size":[300,120,50],"tags":["fz"]}],
  "items": {"u":{"size":[20,20,20],"domain":{"slots":"seats"}}},
  "entities": [{"id":1,"item":"u","tags":["a","loud"]},{"id":2,"item":"u","tags":["b","loud"]},{"id":3,"item":"u","tags":["c"]},{"id":4,"item":"u","tags":["d"]}],
  "rules": [
    {"type":"unplaced","target":"*"},
    {"type":"distance","from":"#a","to":"#b","min_dist":120,"metric":"l1"},
    {"type":"distance","from":"#c","to":"#d","max_dist":110,"metric":"l2","soft":true,"weight":2},
    {"type":"zone_load","target":"#loud","zone":"#fz","max_count":1,"soft":true,"weight":5}
  ],
  "pipeline": [{"type":"slot_greedy","seed":7,"allow_infeasible":true},{"type":"local_search","seed":7,"max_iterations":5000,"time_budget_ms":1000}]
}`))
		if err != nil {
			t.Fatalf("ParseJSON: %v", err)
		}
		sol, err := runner.Solve(doc)
		if err != nil || !sol.Feasible {
			t.Fatalf("unexpected 2d solve result: err=%v sol=%+v", err, sol)
		}
		seen := make(map[int32]bool)
		for _, e := range sol.Entities {
			if !e.Placed || e.Slot == director.NoSlot || seen[e.Slot] {
				t.Fatalf("invalid slot assignment: %+v", e)
			}
			seen[e.Slot] = true
		}
	})

	for _, tc := range []struct{ name, want, src string }{
		{"default slots", "slot_greedy", `world: {min: [0,0,0], max: [300,200,50]}
slot_groups: {s: [{anchor: [20,20,0]}, {anchor: [120,20,0]}]}
items: {u: {size: [10,10,10], domain: {slots: s}}}
entities: [{id: 1, item: u}, {id: 2, item: u}]
rules: [{type: unplaced, target: "*"}]`},
		{"default box", "extreme_points", `world: {min: [0,0,0], max: [200,200,100]}
items: {b: {size: [20,20,20]}}
entities: [{id: 1, item: b}, {id: 2, item: b}]
rules: [{type: no_collision}, {type: unplaced, target: "*"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := schema.ParseYAML([]byte(tc.src))
			if err != nil {
				t.Fatalf("ParseYAML: %v", err)
			}
			sol, err := runner.Solve(doc)
			if err != nil || !sol.Feasible || len(sol.Stages) != 2 || sol.Stages[0].Type != tc.want {
				t.Fatalf("unexpected default pipeline: err=%v sol=%+v", err, sol)
			}
		})
	}
}

func TestRunnerLimitsAndErrors(t *testing.T) {
	base, err := schema.ParseYAML([]byte(`world: {min: [0,0,0], max: [200,200,200]}
items: {box: {size: [10,10,10]}}
entities: [{id: 1, item: box, count: 2, anchor: [10,10,0]}]
rules: [{type: no_collision}]
pipeline: [{type: local_search, max_iterations: 500, time_budget_ms: 500}, {type: local_search, max_iterations: 10}]`))
	if err != nil {
		t.Fatalf("ParseYAML: %v", err)
	}
	for _, tc := range []struct {
		name   string
		limits schema.Limits
	}{
		{"MaxPipelineStages", schema.Limits{MaxPipelineStages: 1}},
		{"MaxIterations", schema.Limits{MaxIterations: 100}},
		{"MaxTimeBudget", schema.Limits{MaxTimeBudget: 100 * time.Millisecond}},
	} {
		t.Run("limit_"+tc.name, func(t *testing.T) {
			if _, err := runner.SolveWithLimits(base, tc.limits); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	exact := schema.Limits{MaxPipelineStages: 2, MaxIterations: 500, MaxTimeBudget: 500 * time.Millisecond}
	if _, err := runner.SolveWithLimits(base, exact); err != nil {
		t.Fatalf("expected exact boundary limits to pass, got: %v", err)
	}

	t.Run("err_force_unplaced", func(t *testing.T) {
		doc, err := schema.ParseYAML([]byte(`items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b}]` + "\n" + `pipeline: [{type: force}]`))
		if err != nil {
			t.Fatalf("ParseYAML: %v", err)
		}
		if _, err := runner.Solve(doc); err == nil {
			t.Fatal("expected error for force on unplaced entity")
		}
	})

	t.Run("limit_force_MaxIterations", func(t *testing.T) {
		doc, err := schema.ParseYAML([]byte(`world: {min: [0,0,0], max: [200,200,200]}` + "\n" + `items: {b: {size: [10,10,10]}}` + "\n" + `entities: [{id: 1, item: b, anchor: [10,10,0]}]` + "\n" + `pipeline: [{type: force, max_iterations: 500}]`))
		if err != nil {
			t.Fatalf("ParseYAML: %v", err)
		}
		if _, err := runner.SolveWithLimits(doc, schema.Limits{MaxIterations: 100}); err == nil {
			t.Fatal("expected error for force max_iterations over limit")
		}
		if _, err := runner.SolveWithLimits(doc, schema.Limits{MaxIterations: 500}); err != nil {
			t.Fatalf("expected force max_iterations == limit to pass, got %v", err)
		}
	})
}
