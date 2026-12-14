// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package rust provides building blocks for Rust projects.
package rust

import (
	"path/filepath"

	"github.com/siderolabs/kres/internal/config"
	"github.com/siderolabs/kres/internal/dag"
	"github.com/siderolabs/kres/internal/output/dockerfile"
	"github.com/siderolabs/kres/internal/output/dockerfile/step"
	"github.com/siderolabs/kres/internal/output/ghworkflow"
	"github.com/siderolabs/kres/internal/output/gitignore"
	"github.com/siderolabs/kres/internal/output/makefile"
	"github.com/siderolabs/kres/internal/project/meta"
)

// Toolchain provides the Rust compiler, cargo and the project sources.
//
// The toolchain is assembled from the Sidero Labs images: rustc is a scratch package
// which is dynamically linked against the libraries of the tools and llvm images,
// so all three are layered together.
type Toolchain struct {
	dag.BaseNode

	meta *meta.Options

	// ToolsVersion is the tag of the tools image.
	ToolsVersion string `yaml:"toolsVersion"`
	// LLVMVersion is the tag of the llvm image.
	LLVMVersion string `yaml:"llvmVersion"`
	// RustcVersion is the tag of the rustc image.
	RustcVersion string `yaml:"rustcVersion"`
	// ToolsImage overrides the tools image.
	ToolsImage string `yaml:"toolsImage"`
	// LLVMImage overrides the llvm image.
	LLVMImage string `yaml:"llvmImage"`
	// RustcImage overrides the rustc image.
	RustcImage string `yaml:"rustcImage"`
	// Flags is the default value of RUSTFLAGS.
	Flags string `yaml:"flags"`
}

// NewToolchain builds Toolchain with default values.
func NewToolchain(meta *meta.Options) *Toolchain {
	meta.BuildArgs.Add("RUST_TOOLS_IMAGE", "RUST_LLVM_IMAGE", "RUSTC_IMAGE", "RUSTFLAGS")
	meta.CargoHome = "/cargo"
	meta.CargoTargetPath = "/target"

	return &Toolchain{
		BaseNode: dag.NewBaseNode("rust"),

		meta: meta,

		ToolsVersion: config.RustToolsVersion,
		LLVMVersion:  config.RustLLVMVersion,
		RustcVersion: config.RustcToolchainVersion,
		// rustc defaults to the dynamically linked musl, link statically so that the binaries run in scratch images
		Flags: "-C target-feature=+crt-static",
	}
}

func image(override, name, version string) string {
	if override != "" {
		return override
	}

	return "ghcr.io/siderolabs/" + name + ":" + version
}

// CompileGitignore implements gitignore.Compiler.
func (toolchain *Toolchain) CompileGitignore(output *gitignore.Output) error {
	output.IgnorePath("target")

	return nil
}

// CompileMakefile implements makefile.Compiler.
func (toolchain *Toolchain) CompileMakefile(output *makefile.Output) error {
	output.VariableGroup(makefile.VariableGroupDocker).
		Variable(makefile.OverridableVariable("RUST_TOOLS_IMAGE", image(toolchain.ToolsImage, "tools", toolchain.ToolsVersion))).
		Variable(makefile.OverridableVariable("RUST_LLVM_IMAGE", image(toolchain.LLVMImage, "llvm", toolchain.LLVMVersion))).
		Variable(makefile.OverridableVariable("RUSTC_IMAGE", image(toolchain.RustcImage, "rustc", toolchain.RustcVersion)))

	output.VariableGroup(makefile.VariableGroupCommon).
		Variable(makefile.OverridableVariable("RUSTFLAGS", toolchain.Flags))

	output.Target("rust").
		Description("Prepare Rust base toolchain.").
		Script("@$(MAKE) target-$@").
		Phony()

	return nil
}

// CompileGitHubWorkflow implements ghworkflow.Compiler.
func (toolchain *Toolchain) CompileGitHubWorkflow(output *ghworkflow.Output) error {
	output.AddStep(ghworkflow.DefaultJobName, ghworkflow.Step("rust").SetMakeStep("rust"))

	return nil
}

// CompileDockerfile implements dockerfile.Compiler.
func (toolchain *Toolchain) CompileDockerfile(output *dockerfile.Output) error {
	output.Arg(step.Arg("RUST_TOOLS_IMAGE")).
		Arg(step.Arg("RUST_LLVM_IMAGE")).
		Arg(step.Arg("RUSTC_IMAGE"))

	// COPY --from doesn't expand build arguments, so the images are aliased as stages.
	//
	// The stages are not pinned to the build platform: the build is native for each target platform.
	output.Stage("rust-llvm").
		Description("llvm libraries and clang, used by rustc as a linker").
		From("${RUST_LLVM_IMAGE}")

	output.Stage("rust-rustc").
		Description("rustc and cargo").
		From("${RUSTC_IMAGE}")

	output.Stage("rust-ca-certificates").
		Description("CA certificates, so that cargo can verify TLS when fetching crates").
		From("ghcr.io/siderolabs/ca-certificates:" + config.PkgsVersion)

	output.Stage("rust-toolchain").
		Description("base Rust toolchain image").
		From("${RUST_TOOLS_IMAGE}").
		Step(step.Copy("/", "/").From("rust-llvm")).
		Step(step.Copy("/", "/").From("rust-rustc")).
		Step(step.Copy("/", "/").From("rust-ca-certificates")).
		// the bundle has no .crt suffix, so curl doesn't discover it by itself
		Step(step.Env("CARGO_HTTP_CAINFO", "/etc/ssl/certs/ca-certificates")).
		Step(step.Env("SSL_CERT_FILE", "/etc/ssl/certs/ca-certificates")).
		Step(step.Arg("TARGETARCH")).
		Step(step.Env("CARGO_HOME", toolchain.meta.CargoHome)).
		Step(step.Env("CARGO_TARGET_DIR", filepath.Join(toolchain.meta.CargoTargetPath, "${TARGETARCH}"))).
		Step(step.Arg("RUSTFLAGS")).
		Step(step.Env("RUSTFLAGS", "${RUSTFLAGS}"))

	base := output.Stage("rust").
		Description("Rust tools and sources").
		From("rust-toolchain").
		Step(step.WorkDir("/src"))

	for _, file := range toolchain.meta.RustSourceFiles {
		base.Step(step.Copy("./"+file, "./"+file))
	}

	for _, directory := range toolchain.meta.RustDirectories {
		base.Step(step.Copy("./"+directory, "./"+directory))
	}

	base.Step(step.Script("cargo fetch --locked").
		MountCache(filepath.Join(toolchain.meta.CargoHome, "registry"), toolchain.meta.GitHubRepository).
		MountCache(filepath.Join(toolchain.meta.CargoHome, "git"), toolchain.meta.GitHubRepository).
		MountCache(toolchain.meta.CargoTargetPath, toolchain.meta.GitHubRepository))

	return nil
}

// SkipAsMakefileDependency implements makefile.SkipAsMakefileDependency.
func (toolchain *Toolchain) SkipAsMakefileDependency() {
}
