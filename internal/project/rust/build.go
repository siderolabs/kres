// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package rust

import (
	"fmt"
	"path/filepath"

	"github.com/siderolabs/kres/internal/dag"
	"github.com/siderolabs/kres/internal/output/dockerfile"
	"github.com/siderolabs/kres/internal/output/dockerfile/step"
	"github.com/siderolabs/kres/internal/output/ghworkflow"
	"github.com/siderolabs/kres/internal/output/makefile"
	"github.com/siderolabs/kres/internal/project/meta"
)

// Build produces the binary of a Rust program for the target platform.
type Build struct {
	dag.BaseNode

	meta *meta.Options

	// ExtraArgs are extra arguments for `cargo build`.
	ExtraArgs string `yaml:"extraArgs"`
}

// NewBuild initializes Build.
func NewBuild(meta *meta.Options, name string) *Build {
	return &Build{
		BaseNode: dag.NewBaseNode(name),

		meta: meta,
	}
}

// artifact is the name of the built binary, the architecture is expanded by Docker.
func (build *Build) artifact() string {
	return build.Name() + "-linux-${TARGETARCH}"
}

// CompileDockerfile implements dockerfile.Compiler.
func (build *Build) CompileDockerfile(output *dockerfile.Output) error {
	extraArgs := ""
	if build.ExtraArgs != "" {
		extraArgs = " " + build.ExtraArgs
	}

	// the target is explicit, so that RUSTFLAGS don't apply to proc-macros and build scripts,
	// which can't be built with static linking
	//
	// the target directory is a cache mount, so the binary is copied out of it in the same step
	script := fmt.Sprintf(
		`T="$(rustc --print host-tuple)" && cargo build --release --locked --target "$T" --bin %s%s && cp "${CARGO_TARGET_DIR}/$T/release/%s" /%s`,
		build.Name(), extraArgs, build.Name(), build.artifact(),
	)

	output.Stage(build.Name() + "-build").
		Description("builds " + build.Name()).
		From("rust").
		Step(step.Arg("TARGETARCH")).
		Step(step.Arg("SHA")).
		Step(step.Arg("TAG")).
		Step(step.Script(script).
			MountCache(filepath.Join(build.meta.CargoHome, "registry"), build.meta.GitHubRepository).
			MountCache(filepath.Join(build.meta.CargoHome, "git"), build.meta.GitHubRepository).
			MountCache(build.meta.CargoTargetPath, build.meta.GitHubRepository).
			Env("SHA", "${SHA}").
			Env("TAG", "${TAG}"))

	output.Stage(build.Name()).
		From("scratch").
		Step(step.Arg("TARGETARCH")).
		Step(step.Copy("/"+build.artifact(), "/"+build.artifact()).From(build.Name() + "-build"))

	return nil
}

// CompileMakefile implements makefile.Compiler.
func (build *Build) CompileMakefile(output *makefile.Output) error {
	output.Target(build.Name()).
		Description(fmt.Sprintf("Builds executable for %s.", build.Name())).
		Script("@$(MAKE) local-$@ DEST=$(ARTIFACTS)").
		Phony()

	return nil
}

// CompileGitHubWorkflow implements ghworkflow.Compiler.
func (build *Build) CompileGitHubWorkflow(output *ghworkflow.Output) error {
	output.AddStep(
		ghworkflow.DefaultJobName,
		ghworkflow.Step(build.Name()).SetMakeStep(build.Name()),
	)

	return nil
}

// Entrypoint implements dockerfile.CmdCompiler.
func (build *Build) Entrypoint() string {
	return build.artifact()
}
