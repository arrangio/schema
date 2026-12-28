# arrangio/schema

Declarative YAML/JSON scene schema, validator, and solver pipeline runner for [`arrangio/core`](https://github.com/arrangio/core).

All DTO structs share identical `json` and `yaml` tags, so YAML and JSON documents round-trip seamlessly (`ParseYAML`, `ParseJSON`, `MarshalYAML`, `MarshalJSON`) with strict unknown-field checking.

## Packages

- **`github.com/arrangio/schema`** — document types, strict YAML/JSON loader, `Build` / `BuildWithLimits` (compiles into `*director.State` via `director.Builder`), `Export`, and `Limits` guardrails
- **`github.com/arrangio/schema/runner`** — executes configurable solver `pipeline` stages (`slot_greedy`, `extreme_points`, `local_search`) and returns a serializable `Solution` with per-stage telemetry

## Quick Start

Example scene in YAML:

```yaml
world:
  min: [0, 0, 0]
  max: [500, 300, 50]

slot_groups:
  seats:
    - { anchor: [50, 50, 0], tags: [front] }
    - { anchor: [150, 50, 0], tags: [front] }
    - { anchor: [50, 200, 0], tags: [back] }
    - { anchor: [150, 200, 0], tags: [back] }

items:
  unit:
    size: [20, 20, 20]
    domain: { slots: seats }

entities:
  - { id: 1, item: unit, tags: [alpha] }
  - { id: 2, item: unit, tags: [beta] }

defaults:
  hard_weight: 10
  soft_weight: 1

rules:
  - { type: unplaced, target: "*" }
  - { type: distance, from: "#alpha", to: "#beta", min_dist: 120, metric: l1 }

pipeline:
  - { type: slot_greedy, seed: 7, allow_infeasible: true }
  - {
      type: local_search,
      seed: 7,
      max_iterations: 5000,
      time_budget_ms: 1000,
      enable_lns: true,
    }
```

How to use `schema` in Go:

```go
doc, err := schema.ParseYAML(data)
if err != nil {
    return err
}
//
sol, err := runner.SolveWithLimits(doc, schema.DefaultWebLimits())
if err != nil {
    return err
}
```

## Built-in Rules

| `type`             | Key fields                                                                                                               |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| `no_collision`     | `target`, `obstacle`                                                                                                     |
| `separation`       | `target`, `obstacle`, `min_distance`                                                                                     |
| `proximity`        | `target`, `to`, `max_distance`                                                                                           |
| `clearance`        | `target`, `obstacle`, `padding`                                                                                          |
| `alignment`        | `target`, `axis` (`x`/`y`/`z`), `radius`                                                                                 |
| `containment`      | `target`, `min`, `max`                                                                                                   |
| `axis_restriction` | `target`, `axis`, `op` (`eq`/`neq`/`lt`/`le`/`gt`/`ge`), `ref`                                                           |
| `orientation`      | `target`, `marker`, `target_vector`                                                                                      |
| `zone_exclusion`   | `target`, `zone`                                                                                                         |
| `distance`         | `from`, `to`, `min_dist`, `max_dist`, `metric` (`l2`/`l1`/`linf`)                                                        |
| `zone_load`        | `target`, `zone`, `min_count`, `max_count`, `prop_index`, `min_prop`, `max_prop`, `active_zone_penalty`, `active_weight` |
| `bbox`             | `target`, `axes` (`xyz`/`xy`/`xz`/`yz`/`x`/`y`/`z`), `mode` (`sum_spans`/`max_span`/`area_xy`/`volume`), `max_limit`     |
| `unplaced`         | `target`, `penalty`                                                                                                      |

## Pipeline

Pipeline can consist of:

- `slot_greedy` — constructive placer for unplaced `DomainSlots` entities (`seed`, `order_noise`, `max_candidates`, `allow_infeasible`).
- `extreme_points` — constructive placer for unplaced `DomainBox` entities (`seed`, `order_noise`, `max_frontier`, `allow_infeasible`).
- `local_search` — simulated annealing with adaptive relaxation and optional LNS (`seed`, `max_iterations`, `time_budget_ms`, `mode`: `strict`/`fixed`/`adaptive`, `enable_lns`, `enable_polishing`, `allow_unplace`, `move_weights`, etc.).

If `pipeline` is omitted, `runner` automatically prepends `slot_greedy` and/or `extreme_points` for any unplaced entities, followed by `local_search`.

## Limits

Pass `schema.Limits` (or `schema.DefaultWebLimits()`) to `BuildWithLimits` / `SolveWithLimits` to cap:

- `MaxEntities`, `MaxSlots`, `MaxZones`, `MaxRules`, `MaxExpandedTerms`
- `MaxWorldSpan` (overflow-safe `uint64` check per axis)
- `MaxPipelineStages`, `MaxIterations`, `MaxTimeBudget`
