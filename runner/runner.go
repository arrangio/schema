package runner

import (
	"fmt"
	"strings"
	"time"

	"github.com/arrangio/core/director"
	"github.com/arrangio/core/solver"
	"github.com/arrangio/schema"
)

// `Solve` builds `doc` and executes its solver `pipeline` without limits
func Solve(doc *schema.Document) (*schema.Solution, error) {
	return SolveWithLimits(doc, schema.Limits{})
}

// `SolveWithLimits` builds `doc`, enforces `limits`, runs its solver `pipeline`, and exports `Solution`
func SolveWithLimits(doc *schema.Document, limits schema.Limits) (*schema.Solution, error) {
	totalStart := time.Now()
	built, err := schema.BuildWithLimits(doc, limits)
	if err != nil {
		return nil, err
	}

	pipeline := doc.Pipeline
	if len(pipeline) == 0 {
		pipeline = defaultPipeline(built.State)
	}
	if limits.MaxPipelineStages > 0 && len(pipeline) > limits.MaxPipelineStages {
		return nil, fmt.Errorf("pipeline stage count %d exceeds limit %d", len(pipeline), limits.MaxPipelineStages)
	}

	sd := director.NewScoreDirector(built.State)
	reports := make([]schema.StageReport, 0, len(pipeline))
	finalScore := sd.CalculateTotalScore()

	for i, stage := range pipeline {
		stageStart := time.Now()
		var report schema.StageReport
		report.Type = stage.Type

		switch stage.Type {
		case "slot_greedy":
			var cfg solver.SlotGreedyConfig
			if stage.Seed != nil {
				cfg.Seed = *stage.Seed
			}
			if stage.OrderNoise != nil {
				cfg.OrderNoise = *stage.OrderNoise
			}
			if stage.MaxCandidates != nil {
				cfg.MaxCandidates = *stage.MaxCandidates
			}
			if stage.AllowInfeasible != nil {
				cfg.AllowInfeasible = *stage.AllowInfeasible
			}
			finalScore = solver.NewSlotGreedyPlacer(cfg).Place(sd)

		case "extreme_points":
			var cfg solver.ExtremePointsConfig
			if stage.Seed != nil {
				cfg.Seed = *stage.Seed
			}
			if stage.OrderNoise != nil {
				cfg.OrderNoise = *stage.OrderNoise
			}
			if stage.MaxFrontier != nil {
				cfg.MaxFrontier = *stage.MaxFrontier
			}
			if stage.AllowInfeasible != nil {
				cfg.AllowInfeasible = *stage.AllowInfeasible
			}
			finalScore = solver.NewExtremePointsPlacer(cfg).Place(sd)

		case "force":
			for _, e := range built.State.Entities {
				if !e.State.Placed {
					return nil, fmt.Errorf("stage[%d] (force): entity %d is not placed", i, e.ID)
				}
			}
			cfg := solver.DefaultForceSolverConfig()
			applyForceOverrides(&cfg, stage)
			if limits.MaxIterations > 0 && cfg.MaxIterations > limits.MaxIterations {
				return nil, fmt.Errorf("stage[%d] (force): max_iterations %d exceeds limit %d", i, cfg.MaxIterations, limits.MaxIterations)
			}
			fs := solver.NewForceSolver(built.State, cfg)
			res := fs.Solve()
			_ = fs.Close()
			report.Iterations = res.Iterations
			finalScore = sd.CalculateTotalScore()

		case "local_search":
			cfg := solver.DefaultLocalSearchConfig()
			if err := applyLocalSearchOverrides(&cfg, stage); err != nil {
				return nil, fmt.Errorf("stage[%d] (local_search): %w", i, err)
			}
			if limits.MaxIterations > 0 && cfg.MaxIterations > limits.MaxIterations {
				return nil, fmt.Errorf("stage[%d] (local_search): max_iterations %d exceeds limit %d", i, cfg.MaxIterations, limits.MaxIterations)
			}
			if limits.MaxTimeBudget > 0 && cfg.TimeBudget > limits.MaxTimeBudget {
				return nil, fmt.Errorf("stage[%d] (local_search): time_budget %s exceeds limit %s", i, cfg.TimeBudget, limits.MaxTimeBudget)
			}
			res := solver.NewLocalSearchSolver(sd, cfg).Solve()
			report.Iterations = res.Iterations
			report.AcceptedMoves = res.AcceptedMoves
			finalScore = res.FinalScore

		default:
			return nil, fmt.Errorf("stage[%d]: unknown stage type %q", i, stage.Type)
		}

		report.DurationMs = float64(time.Since(stageStart).Microseconds()) / 1000.0
		report.Score = schema.Score{Hard: finalScore.Hard, Soft: finalScore.Soft}
		reports = append(reports, report)
	}

	return schema.Export(built.State, finalScore, time.Since(totalStart), reports), nil
}

func defaultPipeline(state *director.State) []schema.StageConfig {
	var hasUnplacedSlots, hasUnplacedBox bool
	for i, e := range state.Entities {
		if e.State.Placed {
			continue
		}
		if i < len(state.Domains) && state.Domains[i].Kind == director.DomainSlots {
			hasUnplacedSlots = true
		} else {
			hasUnplacedBox = true
		}
	}
	var stages []schema.StageConfig
	if hasUnplacedSlots {
		stages = append(stages, schema.StageConfig{Type: "slot_greedy"})
	}
	if hasUnplacedBox {
		stages = append(stages, schema.StageConfig{Type: "extreme_points"})
	}
	stages = append(stages, schema.StageConfig{Type: "local_search"})
	return stages
}

func applyForceOverrides(cfg *solver.ForceSolverConfig, s schema.StageConfig) {
	if s.MaxIterations != nil {
		cfg.MaxIterations = *s.MaxIterations
	}
	if s.InitialAlpha != nil {
		cfg.InitialAlpha = *s.InitialAlpha
	}
	if s.CoolingRate != nil {
		cfg.CoolingRate = *s.CoolingRate
	}
	if s.MinAlpha != nil {
		cfg.MinAlpha = *s.MinAlpha
	}
	if s.MaxStep != nil {
		cfg.MaxStep = *s.MaxStep
	}
	if s.MaxReheats != nil {
		cfg.MaxReheats = *s.MaxReheats
	}
	if s.JitterAmount != nil {
		cfg.JitterAmount = *s.JitterAmount
	}
	if s.NumWorkers != nil {
		cfg.NumWorkers = *s.NumWorkers
	}
	if s.Seed != nil {
		cfg.Seed = *s.Seed
	}
}

func applyLocalSearchOverrides(cfg *solver.LocalSearchConfig, s schema.StageConfig) error {
	if s.Seed != nil {
		cfg.Seed = *s.Seed
	}
	if s.MaxIterations != nil {
		cfg.MaxIterations = *s.MaxIterations
	}
	if s.TimeBudgetMs != nil {
		cfg.TimeBudget = time.Duration(*s.TimeBudgetMs) * time.Millisecond
	}
	if s.Mode != "" {
		switch strings.ToLower(strings.TrimSpace(s.Mode)) {
		case "strict":
			cfg.Mode = solver.RelaxStrict
		case "fixed":
			cfg.Mode = solver.RelaxFixed
		case "adaptive":
			cfg.Mode = solver.RelaxAdaptive
		default:
			return fmt.Errorf("unknown relaxation mode %q", s.Mode)
		}
	}
	if s.InitialTemp != nil {
		cfg.InitialTemp = *s.InitialTemp
	}
	if s.FinalTemp != nil {
		cfg.FinalTemp = *s.FinalTemp
	}
	if s.FixedLambda != nil {
		cfg.FixedLambda = *s.FixedLambda
	}
	if s.InitialLambda != nil {
		cfg.InitialLambda = *s.InitialLambda
	}
	if s.WindowSize != nil {
		cfg.WindowSize = *s.WindowSize
	}
	if s.TargetInfeasibleRatio != nil {
		cfg.TargetInfeasibleRatio = *s.TargetInfeasibleRatio
	}
	if s.Eta0 != nil {
		cfg.Eta0 = *s.Eta0
	}
	if s.MinLambda != nil {
		cfg.MinLambda = *s.MinLambda
	}
	if s.MaxLambda != nil {
		cfg.MaxLambda = *s.MaxLambda
	}
	if s.EnablePolishing != nil {
		cfg.EnablePolishing = *s.EnablePolishing
	}
	if s.PolishFraction != nil {
		cfg.PolishFraction = *s.PolishFraction
	}
	if s.PolishLambda != nil {
		cfg.PolishLambda = *s.PolishLambda
	}
	if s.EnableLNS != nil {
		cfg.EnableLNS = *s.EnableLNS
	}
	if s.LNSStagnation != nil {
		cfg.LNSStagnation = *s.LNSStagnation
	}
	if s.LNSMinFrac != nil {
		cfg.LNSMinFrac = *s.LNSMinFrac
	}
	if s.LNSMaxFrac != nil {
		cfg.LNSMaxFrac = *s.LNSMaxFrac
	}
	if s.AllowUnplace != nil {
		cfg.AllowUnplace = *s.AllowUnplace
	}
	if s.MoveWeights != nil {
		if s.MoveWeights.Shift != nil {
			cfg.MoveWeights.ShiftWeight = *s.MoveWeights.Shift
		}
		if s.MoveWeights.Teleport != nil {
			cfg.MoveWeights.TeleportWeight = *s.MoveWeights.Teleport
		}
		if s.MoveWeights.Rotate != nil {
			cfg.MoveWeights.RotateWeight = *s.MoveWeights.Rotate
		}
		if s.MoveWeights.Swap != nil {
			cfg.MoveWeights.SwapWeight = *s.MoveWeights.Swap
		}
		if s.MoveWeights.Unplace != nil {
			cfg.MoveWeights.UnplaceWeight = *s.MoveWeights.Unplace
		}
	}
	return nil
}
