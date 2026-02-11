package partition

import (
	"context"
	"fmt"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/sirupsen/logrus"

	"github.com/protocol-security/kurtosis-chaos/chaos"
	"github.com/protocol-security/kurtosis-chaos/logging"
	registryapi "github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/value"
)

func init() {
	chaos.MustRegister(
		registryapi.Info{
			Name:        GeneratorName,
			Description: generatorDescription,
			Tags:        []string{chaos.NetworkChaosTag},
		},
		DefaultConfig,
		NewPartitionGenerator,
	)
}

// partitionGenerator generates partition workflows using a pluggable selection strategy.
type partitionGenerator struct {
	config   *Config
	strategy SelectorStrategy

	// numPartitions is set when partitions are randomly generated at runtime.
	numPartitions *value.Value[uint]
	// explicitGroups is set when partition groups are predefined in config.
	explicitGroups [][]string
}

// NewPartitionGenerator creates a new partition generator with automatic strategy selection.
// The strategy is determined by which config is set:
//   - If LabelConfig is set: uses label-based partitioning
//   - If PodNameConfig is set: uses pod-name based partitioning
func NewPartitionGenerator(config Config) (chaos.WorkflowGenerator, error) {
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid partition config: %w", err)
	}

	var (
		strategy       SelectorStrategy
		numPartitions  *value.Value[uint]
		explicitGroups [][]string
	)

	if config.LabelConfig != nil {
		var opts []LabelStrategyOption
		if len(config.LabelConfig.BaseExpressions) > 0 {
			opts = append(opts, WithBaseExpressions(config.LabelConfig.BaseExpressions))
		}
		strategy = NewLabelStrategy(config.LabelConfig.LabelKey, opts...)
		numPartitions = config.LabelConfig.NumPartitions
		explicitGroups = config.LabelConfig.ExplicitGroups
	} else {
		strategy = NewPodNameStrategy()
		numPartitions = config.PodNameConfig.NumPartitions
		explicitGroups = config.PodNameConfig.ExplicitGroups
	}

	if config.Name == "" {
		config.Name = strategy.GetDefaultPrefix()
	}

	if config.Direction == "" {
		config.Direction = v1alpha1.Both
	}

	return &partitionGenerator{
		config:         &config,
		strategy:       strategy,
		numPartitions:  numPartitions,
		explicitGroups: explicitGroups,
	}, nil
}

// Generate produces a partition workflow by querying runtime for entity information.
func (g *partitionGenerator) Generate(
	ctx context.Context,
	rt runtime.Reader,
) (*v1alpha1.Workflow, error) {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey: "partition",
		logging.MethodKey: "Generate",
		"generator-type":  g.strategy.GetName(),
	})

	log.Debug("starting partition generation")

	var entityGroups [][]string
	var err error

	switch {
	case g.explicitGroups != nil:
		log.Debug("using explicit entity groups")
		entityGroups, err = g.generateExplicitGroups(ctx, rt)
	case g.numPartitions != nil:
		log.Debug("generating random entity groups")
		entityGroups, err = g.generateRandomGroups(ctx, rt)
	default:
		return nil, fmt.Errorf("must specify either ExplicitGroups or NumPartitions")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to generate entity groups: %w", err)
	}

	log.WithField("count", len(entityGroups)).Debug("generated entity groups")

	if g.config.FilterOverlaps {
		entityGroups = FilterOverlappingItems(entityGroups)
		log.WithField("count", len(entityGroups)).Debug("filtered overlapping entities")
	}

	log.WithField("direction", g.config.Direction).
		WithField(logging.DurationKey, g.config.Duration).
		Debug("computing partition specs")

	specs, err := g.strategy.ComputePartitionSpecs(entityGroups, g.config.Direction, g.config.Duration)
	if err != nil {
		return nil, fmt.Errorf("failed to compute partition specs: %w", err)
	}

	log.WithField("count", len(specs)).Debug("computed partition specs")

	allSpecs := specs

	selectiveRules := g.getSelectiveAccessRules()
	if len(selectiveRules) > 0 {
		log.WithField("count", len(selectiveRules)).Debug("computing selective access specs")

		selectiveSpecs, err := g.strategy.ComputeSelectiveAccessSpecs(
			entityGroups,
			selectiveRules,
			g.config.Direction,
			g.config.Duration,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to compute selective access specs: %w", err)
		}

		log.WithField("count", len(selectiveSpecs)).Debug("computed selective access specs")
		allSpecs = append(allSpecs, selectiveSpecs...)
	}

	builder := chaos.NewWorkflowConfigBuilder()
	for i := range allSpecs {
		templateName := fmt.Sprintf("%s-partition-%d", g.config.Name, i)
		templateSpec, err := allSpecs[i].ToTemplate(templateName)
		if err != nil {
			return nil, fmt.Errorf("failed to create template spec %d: %w", i, err)
		}
		builder.AddTemplate(templateSpec)
	}

	builtConfig, err := builder.Build(g.config.Name, v1alpha1.TypeParallel)
	if err != nil {
		return nil, fmt.Errorf("failed to build workflow config: %w", err)
	}

	wf, err := builtConfig.Generate(ctx, rt)
	if err != nil {
		return nil, fmt.Errorf("failed to generate workflow: %w", err)
	}

	return wf, nil
}

// generateExplicitGroups validates explicit entity groups against runtime.
func (g *partitionGenerator) generateExplicitGroups(
	ctx context.Context,
	rt runtime.Reader,
) ([][]string, error) {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey: "partition",
		logging.MethodKey: "generateExplicitGroups",
	})

	allEntities := make(map[string]bool)
	for _, group := range g.explicitGroups {
		for _, entity := range group {
			allEntities[entity] = true
		}
	}

	uniqueEntities := make([]string, 0, len(allEntities))
	for entity := range allEntities {
		uniqueEntities = append(uniqueEntities, entity)
	}

	log.WithField("count", len(uniqueEntities)).Debug("validating unique entities")

	if err := g.strategy.ValidateEntities(ctx, rt, uniqueEntities); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	return g.explicitGroups, nil
}

// generateRandomGroups queries runtime and randomly distributes entities into groups.
func (g *partitionGenerator) generateRandomGroups(
	ctx context.Context,
	rt runtime.Reader,
) ([][]string, error) {
	log := logging.G(ctx).WithFields(logrus.Fields{
		logging.ModuleKey: "partition",
		logging.MethodKey: "generateRandomGroups",
	})

	var allEntities []string
	var err error

	targetEntities := g.getTargetEntities()
	if len(targetEntities) > 0 {
		log.WithField("count", len(targetEntities)).Debug("using explicit target entities")
		if err := g.strategy.ValidateEntities(ctx, rt, targetEntities); err != nil {
			return nil, fmt.Errorf("target entity validation failed: %w", err)
		}
		allEntities = targetEntities
	} else {
		log.Debug("querying all entities from runtime")
		allEntities, err = g.strategy.QueryAllEntities(ctx, rt)
		if err != nil {
			return nil, fmt.Errorf("failed to query entities: %w", err)
		}
	}

	log.WithField("count", len(allEntities)).Debug("distributing entities into partitions")

	numParts := g.numPartitions.Sample()

	if numParts == 0 {
		return nil, fmt.Errorf("num partitions must be greater than 0")
	}

	if uint(len(allEntities)) < numParts {
		return nil, fmt.Errorf("not enough entities (%d) to create %d partitions", len(allEntities), numParts)
	}

	groups, err := value.DistributeShuffle(allEntities, numParts)
	if err != nil {
		return nil, fmt.Errorf("failed to distribute entities into groups: %w", err)
	}

	log.WithField("count", len(groups)).Debug("created random groups")

	return groups, nil
}

// getTargetEntities returns strategy-specific target entities from config.
func (g *partitionGenerator) getTargetEntities() []string {
	if g.config.LabelConfig != nil {
		return g.config.LabelConfig.TargetLabels
	}
	return g.config.PodNameConfig.TargetPods
}

// getSelectiveAccessRules returns strategy-specific selective access rules from config.
func (g *partitionGenerator) getSelectiveAccessRules() []SelectiveAccessRule {
	if g.config.LabelConfig != nil {
		return g.config.LabelConfig.SelectiveAccessRules
	}
	return g.config.PodNameConfig.SelectiveAccessRules
}
