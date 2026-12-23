package schema

import (
	"time"

	"github.com/arrangio/core/geometry"
)

// `Vec3` represents a 3d integer vector `[x, y, z]`
type Vec3 [3]int64

// `Point64` converts `Vec3` into `geometry.Point64`
func (v Vec3) Point64() geometry.Point64 {
	return geometry.Point64{X: v[0], Y: v[1], Z: v[2]}
}

// `Document` is the top-level YAML/JSON problem specification
type Document struct {
	World      *World            `json:"world,omitempty" yaml:"world,omitempty"`
	Defaults   *Defaults         `json:"defaults,omitempty" yaml:"defaults,omitempty"`
	SlotGroups map[string][]Slot `json:"slot_groups,omitempty" yaml:"slot_groups,omitempty"`
	Zones      []Zone            `json:"zones,omitempty" yaml:"zones,omitempty"`
	Items      map[string]Item   `json:"items,omitempty" yaml:"items,omitempty"`
	Entities   []Entity          `json:"entities,omitempty" yaml:"entities,omitempty"`
	Rules      []Rule            `json:"rules,omitempty" yaml:"rules,omitempty"`
	Pipeline   []StageConfig     `json:"pipeline,omitempty" yaml:"pipeline,omitempty"`
}

// `World` defines scene bounds and optional spatial grid cell size
type World struct {
	Min      Vec3  `json:"min" yaml:"min"`
	Max      Vec3  `json:"max" yaml:"max"`
	CellSize int64 `json:"cell_size,omitempty" yaml:"cell_size,omitempty"`
}

// `Defaults` sets fallback rule weights when a rule does not set `weight`
type Defaults struct {
	HardWeight *float64 `json:"hard_weight,omitempty" yaml:"hard_weight,omitempty"`
	SoftWeight *float64 `json:"soft_weight,omitempty" yaml:"soft_weight,omitempty"`
}

// `Slot` describes one discrete mounting position inside a slot group
type Slot struct {
	Anchor Vec3     `json:"anchor" yaml:"anchor"`
	Tags   []string `json:"tags,omitempty" yaml:"tags,omitempty"`
}

// `Zone` defines a static spatial region
type Zone struct {
	ID     uint64   `json:"id,omitempty" yaml:"id,omitempty"`
	Name   string   `json:"name,omitempty" yaml:"name,omitempty"`
	Anchor Vec3     `json:"anchor" yaml:"anchor"`
	Size   Vec3     `json:"size" yaml:"size"`
	Tags   []string `json:"tags,omitempty" yaml:"tags,omitempty"`
}

// `Domain` restricts where a movable entity can be placed
type Domain struct {
	Slots string `json:"slots,omitempty" yaml:"slots,omitempty"`
	Min   *Vec3  `json:"min,omitempty" yaml:"min,omitempty"`
	Max   *Vec3  `json:"max,omitempty" yaml:"max,omitempty"`
	Step  *Vec3  `json:"step,omitempty" yaml:"step,omitempty"`
}

// `Item` defines an entity archetype shared by spawned entities
type Item struct {
	Size     Vec3            `json:"size" yaml:"size"`
	Static   bool            `json:"static,omitempty" yaml:"static,omitempty"`
	Rotation string          `json:"rotation,omitempty" yaml:"rotation,omitempty"`
	Props    []float64       `json:"props,omitempty" yaml:"props,omitempty"`
	Facings  map[string]Vec3 `json:"facings,omitempty" yaml:"facings,omitempty"`
	Tags     []string        `json:"tags,omitempty" yaml:"tags,omitempty"`
	Domain   *Domain         `json:"domain,omitempty" yaml:"domain,omitempty"`
}

// `Entity` spawns one or `Count` instances of an `Item`
type Entity struct {
	ID       uint64   `json:"id,omitempty" yaml:"id,omitempty"`
	Item     string   `json:"item" yaml:"item"`
	Count    int      `json:"count,omitempty" yaml:"count,omitempty"`
	Anchor   *Vec3    `json:"anchor,omitempty" yaml:"anchor,omitempty"`
	Slot     *int32   `json:"slot,omitempty" yaml:"slot,omitempty"`
	Rotation uint8    `json:"rotation,omitempty" yaml:"rotation,omitempty"`
	Placed   *bool    `json:"placed,omitempty" yaml:"placed,omitempty"`
	Tags     []string `json:"tags,omitempty" yaml:"tags,omitempty"`
	Domain   *Domain  `json:"domain,omitempty" yaml:"domain,omitempty"`
}

// `Rule` describes one built-in rule from `core/rules`
type Rule struct {
	Type   string   `json:"type" yaml:"type"`
	Hard   *bool    `json:"hard,omitempty" yaml:"hard,omitempty"`
	Soft   *bool    `json:"soft,omitempty" yaml:"soft,omitempty"`
	Weight *float64 `json:"weight,omitempty" yaml:"weight,omitempty"`

	// selectors
	Target   string `json:"target,omitempty" yaml:"target,omitempty"`
	Obstacle string `json:"obstacle,omitempty" yaml:"obstacle,omitempty"`
	From     string `json:"from,omitempty" yaml:"from,omitempty"`
	To       string `json:"to,omitempty" yaml:"to,omitempty"`
	Zone     string `json:"zone,omitempty" yaml:"zone,omitempty"`

	// spatial and unary parameters
	MinDistance    *int64 `json:"min_distance,omitempty" yaml:"min_distance,omitempty"`
	MaxDistance    *int64 `json:"max_distance,omitempty" yaml:"max_distance,omitempty"`
	RequireClosest bool   `json:"require_closest,omitempty" yaml:"require_closest,omitempty"`
	Padding        *Vec3  `json:"padding,omitempty" yaml:"padding,omitempty"`
	Axis           string `json:"axis,omitempty" yaml:"axis,omitempty"`
	Op             string `json:"op,omitempty" yaml:"op,omitempty"`
	Ref            *int64 `json:"ref,omitempty" yaml:"ref,omitempty"`
	Radius         *int64 `json:"radius,omitempty" yaml:"radius,omitempty"`
	Marker         string `json:"marker,omitempty" yaml:"marker,omitempty"`
	TargetVector   *Vec3  `json:"target_vector,omitempty" yaml:"target_vector,omitempty"`
	Min            *Vec3  `json:"min,omitempty" yaml:"min,omitempty"`
	Max            *Vec3  `json:"max,omitempty" yaml:"max,omitempty"`

	// relational distance rule parameters
	MinBound *float64 `json:"min_dist,omitempty" yaml:"min_dist,omitempty"`
	MaxBound *float64 `json:"max_dist,omitempty" yaml:"max_dist,omitempty"`
	Metric   string   `json:"metric,omitempty" yaml:"metric,omitempty"`

	// zone load rule parameters
	MinCount          *int32   `json:"min_count,omitempty" yaml:"min_count,omitempty"`
	MaxCount          *int32   `json:"max_count,omitempty" yaml:"max_count,omitempty"`
	PropIndex         *int     `json:"prop_index,omitempty" yaml:"prop_index,omitempty"`
	MinProp           *float64 `json:"min_prop,omitempty" yaml:"min_prop,omitempty"`
	MaxProp           *float64 `json:"max_prop,omitempty" yaml:"max_prop,omitempty"`
	ActiveZonePenalty *float64 `json:"active_zone_penalty,omitempty" yaml:"active_zone_penalty,omitempty"`
	ActiveWeight      *float64 `json:"active_weight,omitempty" yaml:"active_weight,omitempty"`

	// bounding box rule parameters
	Axes     string   `json:"axes,omitempty" yaml:"axes,omitempty"`
	Mode     string   `json:"mode,omitempty" yaml:"mode,omitempty"`
	MaxLimit *float64 `json:"max_limit,omitempty" yaml:"max_limit,omitempty"`

	// unplaced penalty rule parameter
	Penalty *float64 `json:"penalty,omitempty" yaml:"penalty,omitempty"`
}

// `MoveWeightsConfig` overrides move selection weights for `local_search`
type MoveWeightsConfig struct {
	Shift    *int `json:"shift,omitempty" yaml:"shift,omitempty"`
	Teleport *int `json:"teleport,omitempty" yaml:"teleport,omitempty"`
	Rotate   *int `json:"rotate,omitempty" yaml:"rotate,omitempty"`
	Swap     *int `json:"swap,omitempty" yaml:"swap,omitempty"`
	Unplace  *int `json:"unplace,omitempty" yaml:"unplace,omitempty"`
}

// `StageConfig` configures one step in the solver `pipeline`
type StageConfig struct {
	Type string `json:"type" yaml:"type"`

	// shared fields
	Seed          *int64 `json:"seed,omitempty" yaml:"seed,omitempty"`
	MaxIterations *int   `json:"max_iterations,omitempty" yaml:"max_iterations,omitempty"`

	// placer fields (`slot_greedy`, `extreme_points`)
	OrderNoise      *float64 `json:"order_noise,omitempty" yaml:"order_noise,omitempty"`
	MaxCandidates   *int     `json:"max_candidates,omitempty" yaml:"max_candidates,omitempty"`
	MaxFrontier     *int     `json:"max_frontier,omitempty" yaml:"max_frontier,omitempty"`
	AllowInfeasible *bool    `json:"allow_infeasible,omitempty" yaml:"allow_infeasible,omitempty"`

	// `force` solver fields
	InitialAlpha *float64 `json:"initial_alpha,omitempty" yaml:"initial_alpha,omitempty"`
	CoolingRate  *float64 `json:"cooling_rate,omitempty" yaml:"cooling_rate,omitempty"`
	MinAlpha     *float64 `json:"min_alpha,omitempty" yaml:"min_alpha,omitempty"`
	MaxStep      *int64   `json:"max_step,omitempty" yaml:"max_step,omitempty"`
	MaxReheats   *int     `json:"max_reheats,omitempty" yaml:"max_reheats,omitempty"`
	JitterAmount *float64 `json:"jitter_amount,omitempty" yaml:"jitter_amount,omitempty"`
	NumWorkers   *int     `json:"num_workers,omitempty" yaml:"num_workers,omitempty"`

	// `local_search` solver fields
	TimeBudgetMs          *int64             `json:"time_budget_ms,omitempty" yaml:"time_budget_ms,omitempty"`
	Mode                  string             `json:"mode,omitempty" yaml:"mode,omitempty"`
	InitialTemp           *float64           `json:"initial_temp,omitempty" yaml:"initial_temp,omitempty"`
	FinalTemp             *float64           `json:"final_temp,omitempty" yaml:"final_temp,omitempty"`
	FixedLambda           *float64           `json:"fixed_lambda,omitempty" yaml:"fixed_lambda,omitempty"`
	InitialLambda         *float64           `json:"initial_lambda,omitempty" yaml:"initial_lambda,omitempty"`
	WindowSize            *int               `json:"window_size,omitempty" yaml:"window_size,omitempty"`
	TargetInfeasibleRatio *float64           `json:"target_infeasible_ratio,omitempty" yaml:"target_infeasible_ratio,omitempty"`
	Eta0                  *float64           `json:"eta0,omitempty" yaml:"eta0,omitempty"`
	MinLambda             *float64           `json:"min_lambda,omitempty" yaml:"min_lambda,omitempty"`
	MaxLambda             *float64           `json:"max_lambda,omitempty" yaml:"max_lambda,omitempty"`
	EnablePolishing       *bool              `json:"enable_polishing,omitempty" yaml:"enable_polishing,omitempty"`
	PolishFraction        *float64           `json:"polish_fraction,omitempty" yaml:"polish_fraction,omitempty"`
	PolishLambda          *float64           `json:"polish_lambda,omitempty" yaml:"polish_lambda,omitempty"`
	EnableLNS             *bool              `json:"enable_lns,omitempty" yaml:"enable_lns,omitempty"`
	LNSStagnation         *int               `json:"lns_stagnation,omitempty" yaml:"lns_stagnation,omitempty"`
	LNSMinFrac            *float64           `json:"lns_min_frac,omitempty" yaml:"lns_min_frac,omitempty"`
	LNSMaxFrac            *float64           `json:"lns_max_frac,omitempty" yaml:"lns_max_frac,omitempty"`
	AllowUnplace          *bool              `json:"allow_unplace,omitempty" yaml:"allow_unplace,omitempty"`
	MoveWeights           *MoveWeightsConfig `json:"move_weights,omitempty" yaml:"move_weights,omitempty"`
}

// `Limits` defines resource guardrails checked during build and solve
// zero values mean no limit
type Limits struct {
	MaxEntities       int
	MaxSlots          int
	MaxZones          int
	MaxRules          int
	MaxExpandedTerms  int
	MaxWorldSpan      int64
	MaxPipelineStages int
	MaxIterations     int
	MaxTimeBudget     time.Duration
}

// `DefaultWebLimits` returns conservative guardrails for public web or playground use
func DefaultWebLimits() Limits {
	return Limits{
		MaxEntities:       500,
		MaxSlots:          1000,
		MaxZones:          100,
		MaxRules:          500,
		MaxExpandedTerms:  50_000,
		MaxWorldSpan:      100_000,
		MaxPipelineStages: 8,
		MaxIterations:     200_000,
		MaxTimeBudget:     10 * time.Second,
	}
}

// `Score` holds fixed-point hard and soft objective totals
type Score struct {
	Hard int64 `json:"hard" yaml:"hard"`
	Soft int64 `json:"soft" yaml:"soft"`
}

// `PlacedEntity` is the exported final pose of one entity
type PlacedEntity struct {
	ID       uint64 `json:"id" yaml:"id"`
	Anchor   Vec3   `json:"anchor" yaml:"anchor"`
	Rotation uint8  `json:"rotation" yaml:"rotation"`
	Slot     int32  `json:"slot" yaml:"slot"`
	Placed   bool   `json:"placed" yaml:"placed"`
}

// `StageReport` summarizes execution of one pipeline stage
type StageReport struct {
	Type          string  `json:"type" yaml:"type"`
	DurationMs    float64 `json:"duration_ms" yaml:"duration_ms"`
	Iterations    int     `json:"iterations" yaml:"iterations"`
	AcceptedMoves int     `json:"accepted_moves" yaml:"accepted_moves"`
	Score         Score   `json:"score" yaml:"score"`
}

// `Solution` is the exported result of solving a `Document`
type Solution struct {
	Feasible   bool           `json:"feasible" yaml:"feasible"`
	Score      Score          `json:"score" yaml:"score"`
	DurationMs float64        `json:"duration_ms" yaml:"duration_ms"`
	Entities   []PlacedEntity `json:"entities" yaml:"entities"`
	Stages     []StageReport  `json:"stages,omitempty" yaml:"stages,omitempty"`
}
