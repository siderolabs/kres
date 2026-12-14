// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package rust

import (
	"path/filepath"

	"github.com/siderolabs/kres/internal/dag"
	"github.com/siderolabs/kres/internal/output/dockerfile"
	"github.com/siderolabs/kres/internal/output/dockerfile/step"
	"github.com/siderolabs/kres/internal/output/makefile"
	"github.com/siderolabs/kres/internal/project/meta"
)

// Rustfmt checks the formatting of the Rust sources with rustfmt.
//
//nolint:govet
type Rustfmt struct {
	dag.BaseNode

	meta *meta.Options
}

// NewRustfmt initializes Rustfmt.
func NewRustfmt(meta *meta.Options) *Rustfmt {
	return &Rustfmt{
		BaseNode: dag.NewBaseNode("lint-rustfmt"),

		meta: meta,
	}
}

// CompileDockerfile implements dockerfile.Compiler.
func (lint *Rustfmt) CompileDockerfile(output *dockerfile.Output) error {
	output.Stage(lint.Name()).
		Description("runs rustfmt").
		From("rust").
		Step(step.Script("cargo fmt --all --check"))

	return nil
}

// CompileMakefile implements makefile.Compiler.
func (lint *Rustfmt) CompileMakefile(output *makefile.Output) error {
	output.Target(lint.Name()).
		Description("Runs rustfmt check.").
		Script("@$(MAKE) target-$@").
		Phony()

	return nil
}

// Clippy runs the clippy linter.
type Clippy struct {
	dag.BaseNode

	meta *meta.Options

	// ExtraArgs are extra arguments for `cargo clippy`, passed before the lint flags.
	ExtraArgs string `yaml:"extraArgs"`
}

// NewClippy initializes Clippy.
func NewClippy(meta *meta.Options) *Clippy {
	return &Clippy{
		BaseNode: dag.NewBaseNode("lint-clippy"),

		meta: meta,
	}
}

// CompileDockerfile implements dockerfile.Compiler.
func (clippy *Clippy) CompileDockerfile(output *dockerfile.Output) error {
	// the target is explicit, so that RUSTFLAGS don't apply to proc-macros and build scripts
	script := `cargo clippy --locked --all-targets --target "$(rustc --print host-tuple)"`
	if clippy.ExtraArgs != "" {
		script += " " + clippy.ExtraArgs
	}

	script += " -- -D warnings"

	output.Stage(clippy.Name()).
		Description("runs clippy").
		From("rust").
		Step(step.Script(script).
			MountCache(filepath.Join(clippy.meta.CargoHome, "registry"), clippy.meta.GitHubRepository).
			MountCache(filepath.Join(clippy.meta.CargoHome, "git"), clippy.meta.GitHubRepository).
			MountCache(clippy.meta.CargoTargetPath, clippy.meta.GitHubRepository))

	return nil
}

// CompileMakefile implements makefile.Compiler.
func (clippy *Clippy) CompileMakefile(output *makefile.Output) error {
	output.Target(clippy.Name()).
		Description("Runs clippy linter.").
		Script("@$(MAKE) target-$@").
		Phony()

	return nil
}
