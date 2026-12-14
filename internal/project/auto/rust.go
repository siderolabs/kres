// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package auto

import (
	"errors"
	"fmt"

	"github.com/siderolabs/kres/internal/config"
	"github.com/siderolabs/kres/internal/project/common"
	"github.com/siderolabs/kres/internal/project/meta"
	"github.com/siderolabs/kres/internal/project/rust"
)

// DetectRust checks if project at rootPath is a Rust (cargo) project.
//
// Cargo manifests are not parsed: the binaries to build are listed in the configuration.
func (builder *builder) DetectRust() (bool, error) {
	// skip detecting additional build steps if Pkgfile is detected
	if builder.meta.ContainerImageFrontend != config.ContainerImageFrontendDockerfile {
		return false, nil
	}

	exists, err := fileExists(builder.rootPath, "Cargo.toml")
	if err != nil || !exists {
		return false, err
	}

	lockExists, err := fileExists(builder.rootPath, "Cargo.lock")
	if err != nil {
		return false, err
	}

	if !lockExists {
		return false, errors.New("Cargo.lock is required for Rust projects") //nolint:staticcheck
	}

	var cfg Rust

	if err = builder.meta.Config.Load(&cfg); err != nil {
		return false, err
	}

	for _, binary := range cfg.Binaries {
		if binary.Name == "" {
			return false, errors.New("Rust binary name is required") //nolint:staticcheck
		}

		builder.meta.RustBinaries = append(builder.meta.RustBinaries, meta.RustBinary{
			Name:         binary.Name,
			DisableImage: binary.DisableImage,
		})
	}

	files := []string{"Cargo.toml", "Cargo.lock"}

	for _, file := range []string{"build.rs", "rust-toolchain.toml", "rustfmt.toml", ".rustfmt.toml", "clippy.toml", ".clippy.toml"} {
		exists, err = fileExists(builder.rootPath, file)
		if err != nil {
			return false, err
		}

		if exists {
			files = append(files, file)
		}
	}

	builder.meta.SourceFiles = append(builder.meta.SourceFiles, files...)
	builder.meta.RustSourceFiles = append(builder.meta.RustSourceFiles, files...)

	for _, dir := range []string{
		".cargo",   // cargo configuration
		"src",      // sources of the root package
		"crates",   // workspace members
		"tests",    // integration tests
		"benches",  // benchmarks
		"examples", // examples
	} {
		exists, err = directoryExists(builder.rootPath, dir)
		if err != nil {
			return false, err
		}

		if exists {
			builder.meta.Directories = append(builder.meta.Directories, dir)
			builder.meta.RustDirectories = append(builder.meta.RustDirectories, dir)
		}
	}

	for _, dir := range cfg.ExtraDirectories {
		exists, err = directoryExists(builder.rootPath, dir)
		if err != nil {
			return false, err
		}

		if !exists {
			return false, fmt.Errorf("extra Rust directory %q does not exist", dir)
		}

		builder.meta.Directories = append(builder.meta.Directories, dir)
		builder.meta.RustDirectories = append(builder.meta.RustDirectories, dir)
	}

	return true, nil
}

// BuildRust builds project structure for Rust project.
func (builder *builder) BuildRust() error {
	// toolchain as the root of the tree
	toolchain := rust.NewToolchain(builder.meta)
	toolchain.AddInput(builder.commonInputs...)

	// linters
	lint := rust.NewRustfmt(builder.meta)
	lint.AddInput(toolchain)

	clippy := rust.NewClippy(builder.meta)
	clippy.AddInput(toolchain)

	builder.targets = append(builder.targets, lint, clippy)
	builder.lintInputs = append(builder.lintInputs, lint, clippy)

	// unit-tests
	unitTests := rust.NewUnitTests(builder.meta)
	unitTests.AddInput(toolchain)

	builder.targets = append(builder.targets, unitTests)

	// binaries
	for _, binary := range builder.meta.RustBinaries {
		build := rust.NewBuild(builder.meta, binary.Name)
		build.AddInput(toolchain)

		builder.targets = append(builder.targets, build)

		if !binary.DisableImage {
			image := common.NewImage(builder.meta, binary.Name)
			image.AddInput(build, builder.lintTarget)

			builder.targets = append(builder.targets, image)
		}
	}

	return nil
}
