// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package common

import (
	"github.com/siderolabs/gen/xslices"

	"github.com/siderolabs/kres/internal/dag"
	"github.com/siderolabs/kres/internal/output/makefile"
	"github.com/siderolabs/kres/internal/output/renovate"
	"github.com/siderolabs/kres/internal/project/meta"
)

const renovateLocalCommand = `@docker run --rm \
	` + DockerRunSELinuxOpt + ` \
	` + DockerRunUserRef + ` \
	-v $(PWD):/src \
	-w /src \
	-e GITHUB_TOKEN \
	-e LOG_LEVEL=debug \
	-e RENOVATE_PLATFORM=local \
	-e RENOVATE_DRY_RUN=full \
renovate/renovate`

// Renovate is a node that represents the renovate configuration.
type Renovate struct {
	dag.BaseNode

	meta *meta.Options

	CustomDatasources map[string]CustomDatasource `yaml:"customDatasources,omitempty"`
	CustomManagers    []CustomManager             `yaml:"customManagers,omitempty"`
	PackageRules      []PackageRule               `yaml:"packageRules,omitempty"`
	Enabled           bool                        `yaml:"enabled"`
}

// CustomDatasource represents a custom datasource.
type CustomDatasource struct {
	DefaultRegistryURLTemplate string   `yaml:"defaultRegistryUrlTemplate,omitempty"`
	Format                     string   `yaml:"format,omitempty"`
	TransformTemplates         []string `yaml:"transformTemplates,omitempty"`
}

// CustomManager represents a custom manager.
type CustomManager struct {
	CustomType          string   `yaml:"customType"`
	DataSourceTemplate  string   `yaml:"datasourceTemplate,omitempty"`
	DepNameTemplate     string   `yaml:"depNameTemplate,omitempty"`
	VersioningTemplate  string   `yaml:"versioningTemplate"`
	ManagerFilePatterns []string `yaml:"managerFilePatterns"`
	MatchStrings        []string `yaml:"matchStrings"`
}

// PackageRule represents a package rule.
type PackageRule struct {
	Enabled           *bool    `yaml:"enabled,omitempty"`
	AllowedVersions   string   `yaml:"allowedVersions,omitempty"`
	Versioning        string   `yaml:"versioning,omitempty"`
	MatchDatasources  []string `yaml:"matchDatasources,omitempty"`
	MatchFileNames    []string `yaml:"matchFileNames,omitempty"`
	MatchPaths        []string `yaml:"matchPaths,omitempty"`
	MatchPackageNames []string `yaml:"matchPackageNames,omitempty"`
}

// NewRenovate creates a new Renovate node.
func NewRenovate(meta *meta.Options) *Renovate {
	return &Renovate{
		BaseNode: dag.NewBaseNode("renovate"),

		meta: meta,

		Enabled: true,
	}
}

// CompileRenovate implements renovate.Compiler.
func (r *Renovate) CompileRenovate(o *renovate.Output) error {
	if !r.Enabled {
		return nil
	}

	o.Enable()

	if len(r.CustomDatasources) > 0 {
		datasources := make(map[string]renovate.CustomDatasource, len(r.CustomDatasources))

		for k, v := range r.CustomDatasources {
			datasources[k] = renovate.CustomDatasource{
				DefaultRegistryURLTemplate: v.DefaultRegistryURLTemplate,
				Format:                     v.Format,
				TransformTemplates:         v.TransformTemplates,
			}
		}

		o.CustomDatasources(datasources)
	}

	o.CustomManagers(xslices.Map(r.CustomManagers, func(cm CustomManager) renovate.CustomManager {
		return renovate.CustomManager{
			CustomType:          cm.CustomType,
			DataSourceTemplate:  cm.DataSourceTemplate,
			DepNameTemplate:     cm.DepNameTemplate,
			ManagerFilePatterns: xslices.Map(cm.ManagerFilePatterns, func(s string) string { return "/" + s + "/" }),
			MatchStrings:        cm.MatchStrings,
			VersioningTemplate:  cm.VersioningTemplate,
		}
	}))

	o.PackageRules(xslices.Map(r.PackageRules, func(pr PackageRule) renovate.PackageRule {
		return renovate.PackageRule{
			Enabled:           pr.Enabled,
			AllowedVersions:   pr.AllowedVersions,
			MatchDatasources:  pr.MatchDatasources,
			MatchFileNames:    pr.MatchFileNames,
			MatchPaths:        pr.MatchPaths,
			MatchPackageNames: pr.MatchPackageNames,
			Versioning:        pr.Versioning,
		}
	}))

	return nil
}

// CompileMakefile implements makefile.Compiler.
func (r *Renovate) CompileMakefile(output *makefile.Output) error {
	if !r.Enabled {
		return nil
	}

	DeclareDockerRunUser(output)

	output.Target("renovate-local").
		Phony().
		Description("runs renovate locally to check syntax and test configuration").
		Script(renovateLocalCommand)

	return nil
}
