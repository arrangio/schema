package schema

import (
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"github.com/arrangio/core/director"
	"github.com/arrangio/core/entity"
	"github.com/arrangio/core/geometry"
	"github.com/arrangio/core/rules"
	"github.com/arrangio/core/tags"
	"github.com/arrangio/core/zones"
)

// `Built` holds the compiled `director.State` and lookup maps for external callers
type Built struct {
	State            *director.State
	Entities         []*entity.Entity
	SlotGroupIndices map[string]uint16
	TagBits          map[string]int
}

type tagRegistry struct {
	bits map[string]int
}

func newTagRegistry() *tagRegistry {
	return &tagRegistry{bits: make(map[string]int)}
}

func (r *tagRegistry) getOrRegister(name string) (int, error) {
	if bit, ok := r.bits[name]; ok {
		return bit, nil
	}
	bit := len(r.bits)
	if bit > math.MaxUint16 {
		return 0, fmt.Errorf("too many distinct tags: max 65536")
	}
	r.bits[name] = bit
	return bit, nil
}

func (r *tagRegistry) mask(names []string) (tags.Mask, error) {
	var m tags.Mask
	for _, name := range names {
		bit, err := r.getOrRegister(name)
		if err != nil {
			return tags.Mask{}, err
		}
		m = m.With(bit)
	}
	return m, nil
}

// `Build` validates and compiles `doc` into a `director.State` without limits
func Build(doc *Document) (*Built, error) {
	return BuildWithLimits(doc, Limits{})
}

// `BuildWithLimits` validates `doc` against `limits` and compiles it via `director.Builder`
func BuildWithLimits(doc *Document, limits Limits) (*Built, error) {
	if doc == nil {
		return nil, fmt.Errorf("document cannot be nil")
	}

	defaultHardW := 1.0
	defaultSoftW := 1.0
	if doc.Defaults != nil {
		if doc.Defaults.HardWeight != nil {
			if err := validateWeight(*doc.Defaults.HardWeight); err != nil {
				return nil, fmt.Errorf("defaults.hard_weight: %w", err)
			}
			defaultHardW = *doc.Defaults.HardWeight
		}
		if doc.Defaults.SoftWeight != nil {
			if err := validateWeight(*doc.Defaults.SoftWeight); err != nil {
				return nil, fmt.Errorf("defaults.soft_weight: %w", err)
			}
			defaultSoftW = *doc.Defaults.SoftWeight
		}
	}

	if limits.MaxZones > 0 && len(doc.Zones) > limits.MaxZones {
		return nil, fmt.Errorf("zone count %d exceeds limit %d", len(doc.Zones), limits.MaxZones)
	}
	if limits.MaxRules > 0 && len(doc.Rules) > limits.MaxRules {
		return nil, fmt.Errorf("rule count %d exceeds limit %d", len(doc.Rules), limits.MaxRules)
	}
	if limits.MaxPipelineStages > 0 && len(doc.Pipeline) > limits.MaxPipelineStages {
		return nil, fmt.Errorf("pipeline stage count %d exceeds limit %d", len(doc.Pipeline), limits.MaxPipelineStages)
	}

	reg := newTagRegistry()

	// register slot groups in deterministic key order
	sgNames := make([]string, 0, len(doc.SlotGroups))
	for name := range doc.SlotGroups {
		sgNames = append(sgNames, name)
	}
	slices.Sort(sgNames)

	totalSlots := 0
	slotGroups := make([]*director.SlotGroup, 0, len(sgNames))
	slotGroupIdx := make(map[string]uint16, len(sgNames))
	var slotAnchors []geometry.Point64
	for _, name := range sgNames {
		rawSlots := doc.SlotGroups[name]
		totalSlots += len(rawSlots)
		if limits.MaxSlots > 0 && totalSlots > limits.MaxSlots {
			return nil, fmt.Errorf("slot count %d exceeds limit %d", totalSlots, limits.MaxSlots)
		}
		defs := make([]director.SlotDef, len(rawSlots))
		for i, sl := range rawSlots {
			mask, err := reg.mask(sl.Tags)
			if err != nil {
				return nil, fmt.Errorf("slot_groups[%q][%d]: %w", name, i, err)
			}
			anchor := sl.Anchor.Point64()
			defs[i] = director.SlotDef{Anchor: anchor, Tags: mask}
			slotAnchors = append(slotAnchors, anchor)
		}
		slotGroupIdx[name] = uint16(len(slotGroups)) // #nosec G115 -- bounded by slot group count
		slotGroups = append(slotGroups, director.NewSlotGroup(defs))
	}

	// compile item archetypes in deterministic key order
	itemNames := make([]string, 0, len(doc.Items))
	for name := range doc.Items {
		itemNames = append(itemNames, name)
	}
	slices.Sort(itemNames)

	type compiledItem struct {
		def    *entity.EntityDef
		tags   []string
		domain *Domain
		size   geometry.Box
	}
	compiledItems := make(map[string]compiledItem, len(itemNames))
	for _, name := range itemNames {
		item := doc.Items[name]
		box, err := toBox(item.Size)
		if err != nil {
			return nil, fmt.Errorf("item %q: %w", name, err)
		}
		rotMask, err := parseRotationMask(item.Rotation)
		if err != nil {
			return nil, fmt.Errorf("item %q: %w", name, err)
		}
		facings, err := toFacings(item.Facings)
		if err != nil {
			return nil, fmt.Errorf("item %q: %w", name, err)
		}
		for pi, p := range item.Props {
			if math.IsNaN(p) || math.IsInf(p, 0) {
				return nil, fmt.Errorf("item %q prop[%d] must be finite", name, pi)
			}
		}
		if _, err := reg.getOrRegister(name); err != nil {
			return nil, fmt.Errorf("item %q: %w", name, err)
		}
		for _, t := range item.Tags {
			if _, err := reg.getOrRegister(t); err != nil {
				return nil, fmt.Errorf("item %q tag %q: %w", name, t, err)
			}
		}
		allTags := make([]string, 0, 1+len(item.Tags))
		allTags = append(allTags, name)
		allTags = append(allTags, item.Tags...)
		compiledItems[name] = compiledItem{
			def:    entity.NewEntityDef(item.Static, rotMask, slices.Clone(item.Props), box, facings),
			tags:   allTags,
			domain: item.Domain,
			size:   box,
		}
	}

	// compile entities
	type entityMeta struct {
		ent    *entity.Entity
		domain *Domain
		slot   *int32
		placed bool
		size   geometry.Box
	}

	usedEntityIDs := make(map[uint64]bool, len(doc.Entities))
	nextEntityID := uint64(1)
	metas := make([]entityMeta, 0, len(doc.Entities))
	entities := make([]*entity.Entity, 0, len(doc.Entities))

	for i, spec := range doc.Entities {
		ci, ok := compiledItems[spec.Item]
		if !ok {
			return nil, fmt.Errorf("entity[%d]: unknown item %q", i, spec.Item)
		}
		count := spec.Count
		if count == 0 {
			count = 1
		}
		if count < 0 {
			return nil, fmt.Errorf("entity[%d]: count must be >= 1, got %d", i, count)
		}
		if count > 1 && spec.Slot != nil {
			return nil, fmt.Errorf("entity[%d]: cannot assign explicit slot when count > 1", i)
		}
		if spec.Rotation > 23 {
			return nil, fmt.Errorf("entity[%d]: rotation %d out of range [0, 23]", i, spec.Rotation)
		}
		if !ci.def.RotationMask.Allows(spec.Rotation) {
			return nil, fmt.Errorf("entity[%d]: rotation %d is not allowed by item %q", i, spec.Rotation, spec.Item)
		}
		if spec.ID != 0 && uint64(count-1) > math.MaxUint64-spec.ID {
			return nil, fmt.Errorf("entity[%d]: id range overflows uint64", i)
		}
		if limits.MaxEntities > 0 && len(entities)+count > limits.MaxEntities {
			return nil, fmt.Errorf("entity count %d exceeds limit %d", len(entities)+count, limits.MaxEntities)
		}

		allTags := make([]string, 0, len(ci.tags)+len(spec.Tags))
		allTags = append(allTags, ci.tags...)
		allTags = append(allTags, spec.Tags...)
		mask, err := reg.mask(allTags)
		if err != nil {
			return nil, fmt.Errorf("entity[%d]: %w", i, err)
		}

		var anchor geometry.Point64
		if spec.Anchor != nil {
			anchor = spec.Anchor.Point64()
		}

		placed := spec.Anchor != nil || spec.Slot != nil
		if spec.Placed != nil {
			placed = *spec.Placed
		}

		dom := ci.domain
		if spec.Domain != nil {
			dom = spec.Domain
		}

		for j := 0; j < count; j++ {
			var entID uint64
			if spec.ID != 0 {
				entID = spec.ID + uint64(j)
			} else {
				for usedEntityIDs[nextEntityID] {
					nextEntityID++
				}
				entID = nextEntityID
				nextEntityID++
			}
			if usedEntityIDs[entID] {
				return nil, fmt.Errorf("duplicate entity id %d", entID)
			}
			usedEntityIDs[entID] = true

			e := entity.NewEntity(ci.def, entID, mask, anchor)
			e.State.Rotation = spec.Rotation
			e.State.Placed = placed
			entities = append(entities, e)
			metas = append(metas, entityMeta{
				ent:    e,
				domain: dom,
				slot:   spec.Slot,
				placed: placed,
				size:   ci.size,
			})
		}
	}

	// compile zones
	usedZoneIDs := make(map[uint64]bool, len(doc.Zones))
	nextZoneID := uint64(1)
	compiledZones := make([]*zones.Zone, 0, len(doc.Zones))
	for i, z := range doc.Zones {
		box, err := toBox(z.Size)
		if err != nil {
			return nil, fmt.Errorf("zone[%d]: %w", i, err)
		}
		var zID uint64
		if z.ID != 0 {
			zID = z.ID
		} else {
			for usedZoneIDs[nextZoneID] {
				nextZoneID++
			}
			zID = nextZoneID
			nextZoneID++
		}
		if usedZoneIDs[zID] {
			return nil, fmt.Errorf("duplicate zone id %d", zID)
		}
		usedZoneIDs[zID] = true

		allTags := make([]string, 0, 1+len(z.Tags))
		if z.Name != "" {
			allTags = append(allTags, z.Name)
		}
		allTags = append(allTags, z.Tags...)
		mask, err := reg.mask(allTags)
		if err != nil {
			return nil, fmt.Errorf("zone[%d]: %w", i, err)
		}

		compiledZones = append(compiledZones, &zones.Zone{
			ID:        zID,
			Name:      z.Name,
			Footprint: geometry.Footprint{Anchor: z.Anchor.Point64(), Shape: box},
			Tags:      mask,
		})
	}

	// resolve world bounds
	worldMin, worldMax, err := resolveWorldBounds(doc.World, compiledZones, entities, slotAnchors, limits.MaxWorldSpan)
	if err != nil {
		return nil, err
	}

	// resolve spatial grid cell size
	cellSize := autoCellSize(entities)
	if doc.World != nil && doc.World.CellSize > 0 {
		cellSize = doc.World.CellSize
	}

	b := director.NewBuilder(worldMin, worldMax, cellSize)
	if limits.MaxExpandedTerms > 0 {
		b.MaxExpandedTerms(limits.MaxExpandedTerms)
	}
	for _, sg := range slotGroups {
		b.AddSlotGroup(sg)
	}
	b.AddEntities(entities...)
	b.AddZones(compiledZones...)

	// assign placement domains and initial slots
	for _, m := range metas {
		if m.ent.Def.IsStatic {
			if m.slot != nil {
				return nil, fmt.Errorf("static entity %d cannot have slot", m.ent.ID)
			}
			continue
		}

		dom, err := resolveDomain(m.domain, worldMin, worldMax, slotGroupIdx)
		if err != nil {
			return nil, fmt.Errorf("entity %d: %w", m.ent.ID, err)
		}
		b.SetDomain(m.ent.ID, dom)

		if m.slot != nil {
			if dom.Kind != director.DomainSlots {
				return nil, fmt.Errorf("entity %d specifies slot %d without a slot domain", m.ent.ID, *m.slot)
			}
			b.SetEntitySlot(m.ent.ID, *m.slot, m.placed)
		} else if !m.placed {
			b.SetEntitySlot(m.ent.ID, director.NoSlot, false)
		}
	}

	// compile rules
	for i, r := range doc.Rules {
		if err := addRule(b, r, reg, defaultHardW, defaultSoftW); err != nil {
			return nil, fmt.Errorf("rule[%d] (%s): %w", i, r.Type, err)
		}
	}

	state, err := b.Build()
	if err != nil {
		return nil, fmt.Errorf("build state: %w", err)
	}

	return &Built{
		State:            state,
		Entities:         entities,
		SlotGroupIndices: slotGroupIdx,
		TagBits:          reg.bits,
	}, nil
}

func resolveWorldBounds(w *World, zs []*zones.Zone, es []*entity.Entity, slots []geometry.Point64, maxSpan int64) (geometry.Point64, geometry.Point64, error) {
	var minPt, maxPt geometry.Point64
	if w != nil {
		minPt = w.Min.Point64()
		maxPt = w.Max.Point64()
	} else {
		minPt = geometry.Point64{X: math.MaxInt64, Y: math.MaxInt64, Z: math.MaxInt64}
		maxPt = geometry.Point64{X: math.MinInt64, Y: math.MinInt64, Z: math.MinInt64}
		expand := func(bMin, bMax geometry.Point64) {
			minPt.X, minPt.Y, minPt.Z = min(minPt.X, bMin.X), min(minPt.Y, bMin.Y), min(minPt.Z, bMin.Z)
			maxPt.X, maxPt.Y, maxPt.Z = max(maxPt.X, bMax.X), max(maxPt.Y, bMax.Y), max(maxPt.Z, bMax.Z)
		}
		for _, z := range zs {
			expand(z.WorldBounds())
		}
		for _, e := range es {
			if e.State.Placed {
				expand(e.WorldBounds())
			}
		}
		for _, pt := range slots {
			expand(pt, pt)
		}
		if minPt.X == math.MaxInt64 {
			minPt = geometry.Point64{X: -1000, Y: -1000, Z: -1000}
			maxPt = geometry.Point64{X: 1000, Y: 1000, Z: 1000}
		} else {
			pad := int64(200)
			minPt.X -= pad
			minPt.Y -= pad
			minPt.Z -= pad
			maxPt.X += pad
			maxPt.Y += pad
			maxPt.Z += pad
		}
	}

	if minPt.X >= maxPt.X || minPt.Y >= maxPt.Y || minPt.Z >= maxPt.Z {
		return geometry.Point64{}, geometry.Point64{}, fmt.Errorf("invalid world bounds [%v, %v)", minPt, maxPt)
	}
	if maxSpan > 0 {
		limit := uint64(maxSpan) // #nosec G115 -- maxSpan > 0 checked above
		if uint64(maxPt.X)-uint64(minPt.X) > limit ||
			uint64(maxPt.Y)-uint64(minPt.Y) > limit ||
			uint64(maxPt.Z)-uint64(minPt.Z) > limit {
			return geometry.Point64{}, geometry.Point64{}, fmt.Errorf("world span exceeds limit %d", maxSpan)
		}
	}
	return minPt, maxPt, nil
}

func autoCellSize(entities []*entity.Entity) int64 {
	if len(entities) == 0 {
		return 16
	}
	dims := make([]int64, 0, len(entities))
	for _, e := range entities {
		_, maxB := e.BoundsAt(geometry.Point64{}, e.State.Rotation)
		minB, _ := e.BoundsAt(geometry.Point64{}, e.State.Rotation)
		d := max(maxB.X-minB.X, maxB.Y-minB.Y, maxB.Z-minB.Z)
		if d > 0 {
			dims = append(dims, d)
		}
	}
	if len(dims) == 0 {
		return 16
	}
	slices.Sort(dims)
	median := dims[len(dims)/2]
	if median <= 16 {
		return 16
	}
	shift := bits.Len64(uint64(median - 1))
	if shift > 30 {
		shift = 30
	}
	return int64(1) << shift
}

func resolveDomain(d *Domain, worldMin, worldMax geometry.Point64, slotGroupIdx map[string]uint16) (director.PlacementDomain, error) {
	inclusiveMax := geometry.Point64{X: worldMax.X - 1, Y: worldMax.Y - 1, Z: worldMax.Z - 1}
	if d == nil {
		return director.PlacementDomain{
			Kind: director.DomainBox,
			Min:  worldMin,
			Max:  inclusiveMax,
			Step: geometry.Point64{X: 1, Y: 1, Z: 1},
		}, nil
	}
	if d.Slots != "" {
		if d.Min != nil || d.Max != nil || d.Step != nil {
			return director.PlacementDomain{}, fmt.Errorf("domain cannot mix slots with box bounds")
		}
		sgIdx, ok := slotGroupIdx[d.Slots]
		if !ok {
			return director.PlacementDomain{}, fmt.Errorf("unknown slot group %q", d.Slots)
		}
		return director.PlacementDomain{
			Kind:      director.DomainSlots,
			SlotGroup: sgIdx,
		}, nil
	}

	minPt := worldMin
	maxPt := inclusiveMax
	step := geometry.Point64{X: 1, Y: 1, Z: 1}
	if d.Min != nil {
		minPt = d.Min.Point64()
	}
	if d.Max != nil {
		maxPt = d.Max.Point64()
	}
	if d.Step != nil {
		step = d.Step.Point64()
	}
	if minPt.X > maxPt.X || minPt.Y > maxPt.Y || minPt.Z > maxPt.Z {
		return director.PlacementDomain{}, fmt.Errorf("invalid domain box bounds [%v, %v]", minPt, maxPt)
	}
	if step.X < 1 || step.Y < 1 || step.Z < 1 {
		return director.PlacementDomain{}, fmt.Errorf("domain step must be >= [1, 1, 1], got %v", step)
	}
	return director.PlacementDomain{
		Kind: director.DomainBox,
		Min:  minPt,
		Max:  maxPt,
		Step: step,
	}, nil
}

func addRule(b *director.Builder, r Rule, reg *tagRegistry, defaultHardW, defaultSoftW float64) error {
	isSoft, weight, err := resolveRuleWeight(r, defaultHardW, defaultSoftW)
	if err != nil {
		return err
	}
	attach := func(rule any) {
		if isSoft {
			b.AddSoftRule(rule, weight)
		} else {
			b.AddHardRuleWeighted(rule, weight)
		}
	}

	switch r.Type {
	case "no_collision":
		target, err := parseSelector(r.Target, reg, true)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		obstacle, err := parseSelector(r.Obstacle, reg, true)
		if err != nil {
			return fmt.Errorf("obstacle: %w", err)
		}
		attach(&rules.NoCollisionRule{Target: target, Obstacle: obstacle})

	case "separation":
		if r.MinDistance == nil {
			return fmt.Errorf("min_distance is required")
		}
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		obstacle, err := parseSelector(r.Obstacle, reg, true)
		if err != nil {
			return fmt.Errorf("obstacle: %w", err)
		}
		attach(&rules.SeparationRule{Target: target, Obstacle: obstacle, MinDistance: *r.MinDistance})

	case "proximity":
		if r.MaxDistance == nil {
			return fmt.Errorf("max_distance is required")
		}
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		to, err := parseSelector(r.To, reg, false)
		if err != nil {
			return fmt.Errorf("to: %w", err)
		}
		attach(&rules.ProximityRule{
			Target:  target,
			To:      to,
			MaxDist: *r.MaxDistance,
		})

	case "clearance":
		if r.Padding == nil {
			return fmt.Errorf("padding is required")
		}
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		obstacle, err := parseSelector(r.Obstacle, reg, true)
		if err != nil {
			return fmt.Errorf("obstacle: %w", err)
		}
		attach(&rules.ClearanceRule{Target: target, Obstacle: obstacle, Padding: r.Padding.Point64()})

	case "alignment":
		axis, err := parseAxis(r.Axis)
		if err != nil {
			return err
		}
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		radius := int64(50)
		if r.Radius != nil {
			radius = *r.Radius
		}
		attach(&rules.AlignmentRule{Target: target, Axis: axis, Radius: radius})

	case "containment":
		if r.Min == nil || r.Max == nil {
			return fmt.Errorf("min and max are required")
		}
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		attach(&rules.ContainmentRule{Target: target, Min: r.Min.Point64(), Max: r.Max.Point64()})

	case "axis_restriction":
		if r.Ref == nil {
			return fmt.Errorf("ref is required")
		}
		axis, err := parseAxis(r.Axis)
		if err != nil {
			return err
		}
		op, err := parseOp(r.Op)
		if err != nil {
			return err
		}
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		attach(&rules.AxisRestrictionRule{Target: target, Axis: axis, Op: op, Ref: *r.Ref})

	case "orientation":
		if r.Marker == "" || r.TargetVector == nil {
			return fmt.Errorf("marker and target_vector are required")
		}
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		attach(&rules.OrientationRule{Target: target, Marker: r.Marker, TargetVector: r.TargetVector.Point64()})

	case "zone_exclusion":
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		zone, err := parseSelector(r.Zone, reg, false)
		if err != nil {
			return fmt.Errorf("zone: %w", err)
		}
		attach(&rules.ZoneExclusionRule{Target: target, Zone: zone})

	case "distance":
		from, err := parseSelector(r.From, reg, false)
		if err != nil {
			return fmt.Errorf("from: %w", err)
		}
		to, err := parseSelector(r.To, reg, false)
		if err != nil {
			return fmt.Errorf("to: %w", err)
		}
		metric, err := parseMetric(r.Metric)
		if err != nil {
			return err
		}
		var bounds rules.DistanceBounds
		if r.MinBound != nil {
			bounds.MinDist = *r.MinBound
		}
		if r.MaxBound != nil {
			bounds.MaxDist = *r.MaxBound
			bounds.HasMax = true
		}
		attach(rules.DistanceRule{
			From:   from,
			To:     to,
			Bounds: bounds,
			Metric: metric,
		})

	case "zone_load":
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		zoneSel, err := parseSelector(r.Zone, reg, false)
		if err != nil {
			return fmt.Errorf("zone: %w", err)
		}
		zl := rules.ZoneLoadRule{
			Target:       target,
			ZoneSelector: zoneSel,
			PropIndex:    -1,
		}
		if r.PropIndex != nil {
			zl.PropIndex = *r.PropIndex
		}
		if r.MinCount != nil {
			zl.MinCount = *r.MinCount
			zl.HasMinCount = true
		}
		if r.MaxCount != nil {
			zl.MaxCount = *r.MaxCount
			zl.HasMaxCount = true
		}
		if r.MinProp != nil {
			zl.MinProp = *r.MinProp
			zl.HasMinProp = true
		}
		if r.MaxProp != nil {
			zl.MaxProp = *r.MaxProp
			zl.HasMaxProp = true
		}
		if r.ActiveZonePenalty != nil {
			zl.ActiveZonePenalty = *r.ActiveZonePenalty
		}
		if r.ActiveWeight != nil {
			zl.ActiveWeight = *r.ActiveWeight
		}
		attach(zl)

	case "bbox":
		target, err := parseSelector(r.Target, reg, false)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		axes, err := parseBBoxAxes(r.Axes)
		if err != nil {
			return err
		}
		mode, err := parseBBoxMode(r.Mode)
		if err != nil {
			return err
		}
		bb := rules.BoundingBoxRule{
			Target: target,
			Axes:   axes,
			Mode:   mode,
		}
		if r.MaxLimit != nil {
			bb.MaxLimit = *r.MaxLimit
			bb.HasMaxLimit = true
		}
		attach(bb)

	case "unplaced":
		target, err := parseSelector(r.Target, reg, true)
		if err != nil {
			return fmt.Errorf("target: %w", err)
		}
		up := rules.UnplacedPenaltyRule{Target: target}
		if r.Penalty != nil {
			up.Penalty = *r.Penalty
		}
		attach(up)

	default:
		return fmt.Errorf("unknown rule type %q", r.Type)
	}
	return nil
}

func resolveRuleWeight(r Rule, defaultHardW, defaultSoftW float64) (bool, float64, error) {
	if r.Hard != nil && r.Soft != nil && *r.Hard == *r.Soft {
		return false, 0, fmt.Errorf("rule cannot set both hard=%v and soft=%v", *r.Hard, *r.Soft)
	}
	isSoft := (r.Soft != nil && *r.Soft) || (r.Hard != nil && !*r.Hard)
	weight := defaultHardW
	if isSoft {
		weight = defaultSoftW
	}
	if r.Weight != nil {
		if err := validateWeight(*r.Weight); err != nil {
			return false, 0, err
		}
		weight = *r.Weight
	}
	return isSoft, weight, nil
}

func validateWeight(w float64) error {
	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return fmt.Errorf("weight %v must be finite and > 0", w)
	}
	return nil
}

func parseSelector(raw string, reg *tagRegistry, emptyMatchAny bool) (rules.Selector, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		if emptyMatchAny {
			return rules.Selector{MatchAny: true}, nil
		}
		return rules.Selector{}, fmt.Errorf("selector cannot be empty")
	}
	if s == "*" {
		return rules.Selector{MatchAny: true}, nil
	}
	if idStr, ok := strings.CutPrefix(s, "id:"); ok {
		id, err := strconv.ParseUint(idStr, 10, 64)
		if err != nil || id == 0 {
			return rules.Selector{}, fmt.Errorf("invalid entity id selector %q", raw)
		}
		return rules.ByID(id), nil
	}
	name := strings.TrimPrefix(s, "#")
	bit, ok := reg.bits[name]
	if !ok {
		return rules.Selector{}, fmt.Errorf("unknown selector %q", raw)
	}
	return rules.Selector{Mask: tags.NewMask().With(bit)}, nil
}

func toBox(v Vec3) (geometry.Box, error) {
	if v[0] < 1 || v[0] > math.MaxInt16 || v[1] < 1 || v[1] > math.MaxInt16 || v[2] < 1 || v[2] > math.MaxInt16 {
		return geometry.Box{}, fmt.Errorf("invalid box size %v: dimensions must be in [1, %d]", v, math.MaxInt16)
	}
	return geometry.Box{W: int16(v[0]), H: int16(v[1]), D: int16(v[2])}, nil
}

func toFacings(raw map[string]Vec3) (*geometry.Facings, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	f := make(geometry.Facings, len(raw))
	for marker, v := range raw {
		if v[0] < math.MinInt16 || v[0] > math.MaxInt16 || v[1] < math.MinInt16 || v[1] > math.MaxInt16 || v[2] < math.MinInt16 || v[2] > math.MaxInt16 {
			return nil, fmt.Errorf("facing %q vector %v out of int16 range", marker, v)
		}
		f[marker] = geometry.Point{X: int16(v[0]), Y: int16(v[1]), Z: int16(v[2])}
	}
	return &f, nil
}

func parseRotationMask(s string) (geometry.RotationMask, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none":
		return geometry.RotNone, nil
	case "x":
		return geometry.RotAxisX, nil
	case "y":
		return geometry.RotAxisY, nil
	case "z":
		return geometry.RotAxisZ, nil
	case "all":
		return geometry.RotAll24, nil
	default:
		return 0, fmt.Errorf("unknown rotation mode %q", s)
	}
}

func parseAxis(s string) (rules.Axis, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return rules.AxisX, nil
	case "y":
		return rules.AxisY, nil
	case "z":
		return rules.AxisZ, nil
	default:
		return 0, fmt.Errorf("unknown axis %q", s)
	}
}

func parseOp(s string) (rules.Operator, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "eq", "==":
		return rules.OpEq, nil
	case "neq", "not", "!=":
		return rules.OpNot, nil
	case "lt", "<":
		return rules.OpLt, nil
	case "le", "lte", "<=":
		return rules.OpLe, nil
	case "gt", ">":
		return rules.OpGt, nil
	case "ge", "gte", ">=":
		return rules.OpGe, nil
	default:
		return 0, fmt.Errorf("unknown operator %q", s)
	}
}

func parseMetric(s string) (geometry.Metric, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "l2":
		return geometry.L2Metric{}, nil
	case "l1":
		return geometry.L1Metric{}, nil
	case "linf":
		return geometry.LInfMetric{}, nil
	default:
		return nil, fmt.Errorf("unknown metric %q", s)
	}
}

func parseBBoxAxes(s string) (rules.BBoxAxisMask, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "xyz":
		return rules.BBoxAxesXYZ, nil
	case "xy":
		return rules.BBoxAxesXY, nil
	case "xz":
		return rules.BBoxAxisX | rules.BBoxAxisZ, nil
	case "yz":
		return rules.BBoxAxisY | rules.BBoxAxisZ, nil
	case "x":
		return rules.BBoxAxisX, nil
	case "y":
		return rules.BBoxAxisY, nil
	case "z":
		return rules.BBoxAxisZ, nil
	default:
		return 0, fmt.Errorf("unknown bbox axes %q", s)
	}
}

func parseBBoxMode(s string) (rules.BBoxMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "sum_spans":
		return rules.BBoxSumSpans, nil
	case "max_span":
		return rules.BBoxMaxSpan, nil
	case "area_xy":
		return rules.BBoxAreaXY, nil
	case "volume":
		return rules.BBoxVolume, nil
	default:
		return 0, fmt.Errorf("unknown bbox mode %q", s)
	}
}
