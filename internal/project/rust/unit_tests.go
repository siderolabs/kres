// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package rust

import (
	"path/filepath"
	"slices"

	"github.com/siderolabs/kres/internal/dag"
	"github.com/siderolabs/kres/internal/output/dockerfile"
	"github.com/siderolabs/kres/internal/output/dockerfile/step"
	"github.com/siderolabs/kres/internal/output/ghworkflow"
	"github.com/siderolabs/kres/internal/output/makefile"
	"github.com/siderolabs/kres/internal/project/meta"
)

// UnitTests runs unit-tests for the Rust workspace.
type UnitTests struct {
	dag.BaseNode

	meta *meta.Options

	// ExtraArgs are extra arguments for `cargo test`.
	ExtraArgs string `yaml:"extraArgs"`
}

// NewUnitTests initializes UnitTests.
func NewUnitTests(meta *meta.Options) *UnitTests {
	if !slices.Contains(meta.ExtraEnforcedContexts, "unit-tests") {
		meta.ExtraEnforcedContexts = append(meta.ExtraEnforcedContexts, "unit-tests")
	}

	return &UnitTests{
		BaseNode: dag.NewBaseNode("unit-tests-rust"),

		meta: meta,
	}
}

// CompileDockerfile implements dockerfile.Compiler.
func (tests *UnitTests) CompileDockerfile(output *dockerfile.Output) error {
	// the target is explicit, so that RUSTFLAGS don't apply to proc-macros and build scripts
	script := `cargo test --locked --target "$(rustc --print host-tuple)"`
	if tests.ExtraArgs != "" {
		script += " " + tests.ExtraArgs
	}

	output.Stage(tests.Name()).
		Description("runs Rust unit-tests").
		From("rust").
		Step(step.Script(script).
			MountCache(filepath.Join(tests.meta.CargoHome, "registry"), tests.meta.GitHubRepository).
			MountCache(filepath.Join(tests.meta.CargoHome, "git"), tests.meta.GitHubRepository).
			MountCache(tests.meta.CargoTargetPath, tests.meta.GitHubRepository))

	return nil
}

// CompileMakefile implements makefile.Compiler.
func (tests *UnitTests) CompileMakefile(output *makefile.Output) error {
	output.Target(tests.Name()).
		Description("Performs Rust unit tests.").
		Script("@$(MAKE) target-$@").
		Phony()

	return nil
}

// CompileGitHubWorkflow implements ghworkflow.Compiler.
func (tests *UnitTests) CompileGitHubWorkflow(output *ghworkflow.Output) error {
	output.AddStepInParallelJob(
		"unit-tests",
		ghworkflow.GenericRunner,
		nil,
		ghworkflow.Step(tests.Name()).SetMakeStep(tests.Name()),
	)

	if tests.meta.SOPSEnabled {
		output.AddStepAfter(
			"unit-tests",
			"setup-buildx",
			ghworkflow.SOPSSteps()...,
		)
	}

	return nil
}
