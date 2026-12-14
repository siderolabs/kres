// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package config

const (
	// ContainerImageFrontendDockerfile is the dockerfile frontend.
	ContainerImageFrontendDockerfile = "Dockerfile"
	// ContainerImageFrontendPkgfile is the pkgfile frontend.
	ContainerImageFrontendPkgfile = "Pkgfile"

	// BldrImageVersion is the version of bldr image.
	// renovate: datasource=github-releases depName=siderolabs/bldr
	BldrImageVersion = "v0.6.5"

	// CheckOutActionVersion is the version of checkout github action.
	// renovate: datasource=github-tags depName=actions/checkout
	CheckOutActionVersion = "v7.0.1"
	CheckOutActionRef     = "3d3c42e5aac5ba805825da76410c181273ba90b1"
	// CodeCovActionVersion is the version of codecov github action.
	// renovate: datasource=github-tags depName=codecov/codecov-action
	CodeCovActionVersion = "v7.1.1"
	CodeCovActionRef     = "303a32d7a59b442fa8d48b6a1cc6825c09c847a5"
	// ConformVersion is the version of conform used in the conform GitHub workflow.
	// renovate: datasource=github-releases depName=siderolabs/conform
	ConformVersion = "v0.1.0-alpha.33"
	// CreateGitHubAppTokenActionVersion is the version of create github app token action.
	// renovate: datasource=github-tags depName=actions/create-github-app-token
	CreateGitHubAppTokenActionVersion = "v3.4.0"
	CreateGitHubAppTokenActionRef     = "f418cff399f7aef4c2f0ad47e25ca7a6abbdd6fc"
	// DeepCopyVersion is the version of deepcopy.
	// renovate: datasource=go depName=github.com/siderolabs/deep-copy
	DeepCopyVersion = "v0.5.8"
	// DindContainerImageVersion is the version of the dind container image.
	// renovate: datasource=docker versioning=docker depName=docker
	DindContainerImageVersion = "29.10-dind"
	// DockerfileFrontendImageVersion is the version of the dockerfile frontend image.
	// renovate: datasource=docker versioning=docker depName=docker/dockerfile-upstream
	DockerfileFrontendImageVersion = "1.29.0-labs"
	// DownloadArtifactActionVersion is the version of download artifact github action.
	// renovate: datasource=github-tags depName=actions/download-artifact
	DownloadArtifactActionVersion = "v8.0.2"
	DownloadArtifactActionRef     = "9000827ccba6bdab643e8b6fd33ac0654aef8333"
	// GitHubScriptActionVersion is the version of github script action.
	// renovate: datasource=github-tags depName=actions/github-script
	GitHubScriptActionVersion = "v9.0.0"
	GitHubScriptActionRef     = "3a2844b7e9c422d3c10d287c895573f7108da1b3"
	// GoFmtVersion is the version of gofmt.
	// renovate: datasource=go depName=github.com/mvdan/gofumpt
	GoFmtVersion = "v0.12.0"
	// GoImportsVersion is the version of goimports.
	// renovate: datasource=go depName=golang.org/x/tools
	GoImportsVersion = "v0.53.0"
	// GoMockVersion is the version of gomock.
	// renovate: datasource=go depName=github.com/uber-go/mock
	GoMockVersion = "v0.6.0"
	// GolangCIlintVersion is the version of golangci-lint.
	// renovate: datasource=go depName=github.com/golangci/golangci-lint
	GolangCIlintVersion = "v2.15.0"
	// DisVulnCheckVersion is the version of dis-vulncheck.
	// renovate: datasource=go versioning=loose depName=github.com/shanduur/dis-vulncheck
	DisVulnCheckVersion = "v0.0.0-20261125101115-22f75d7796f5"
	// GoVulnCheckVersion is the version of govulncheck.
	// renovate: datasource=go depName=golang.org/x/vuln
	GoVulnCheckVersion = "v1.11.0"
	// GoVersion is the version of Go.
	// renovate: datasource=github-tags extractVersion=^go(?<version>.*)$ depName=golang/go
	GoVersion = "1.27.5"
	// GrpcGatewayVersion is the version of grpc-gateway.
	// renovate: datasource=go depName=github.com/grpc-ecosystem/grpc-gateway
	GrpcGatewayVersion = "v2.34.0"
	// GrpcGoVersion is the version of grpc.
	// renovate: datasource=go depName=google.golang.org/grpc/cmd/protoc-gen-go-grpc
	GrpcGoVersion = "v1.6.2"
	// HelmUnitTestVersion is the version of helm unit test plugin.
	// renovate: datasource=github-tags depName=helm-unittest/helm-unittest
	HelmUnitTestVersion = "v1.3.0"
	// HelmValuesSchemaJSONVersion is the version of helm values-schema-json plugin.
	// renovate: datasource=github-tags depName=losisin/helm-values-schema-json
	HelmValuesSchemaJSONVersion = "v2.6.1"
	// HelmDocsVersion is the version of helm-docs tool.
	// renovate: datasource=github-tags depName=norwoodj/helm-docs
	HelmDocsVersion = "v1.15.1"
	// ImageSignerVersion is the version of the image-signer tool.
	// renovate: datasource=github-releases depName=siderolabs/go-tools
	ImageSignerVersion = "v0.3.2"
	// LoginActionVersion is the version of login github action.
	// renovate: datasource=github-tags depName=docker/login-action
	LoginActionVersion = "v4.8.0"
	LoginActionRef     = "8aa5831fb8d48d8f76594c7ddde61ae58019f550"
	// MarkdownLintCLIVersion is the version of markdownlint.
	// renovate: datasource=npm depName=markdownlint-cli
	MarkdownLintCLIVersion = "0.50.1"
	// BunContainerImageVersion is the default bun container image.
	// renovate: datasource=docker versioning=docker depName=oven/bun
	BunContainerImageVersion = "1.4.5-alpine"
	// NodeContainerImageVersion is the default node container image.
	//
	// NOTE: Check renovate.json for the rules on this before bumping, e.g., pinned versions.
	// As a rule of thumb, we bump only to the versions promoted to be LTS (even [not odd] major versions get promoted after a while, always check).
	//
	// renovate: datasource=docker versioning=docker depName=node
	NodeContainerImageVersion = "26.14.0-alpine"
	// PkgsVersion is the version of pkgs.
	// renovate: datasource=github-tags depName=siderolabs/pkgs
	PkgsVersion = "v1.15.0"
	// RustToolsVersion is the version of the tools image the Rust toolchain is layered on.
	// renovate: datasource=github-tags depName=siderolabs/tools
	RustToolsVersion = "v1.15.0"
	// RustLLVMVersion is the version of the llvm image used by the Rust toolchain.
	// renovate: datasource=github-tags depName=siderolabs/tools
	RustLLVMVersion = "v1.15.0"
	// RustcToolchainVersion is the version of the rustc image.
	// renovate: datasource=github-tags depName=siderolabs/tools-rust
	RustcToolchainVersion = "v1.16.0-alpha.0"
	// ProtobufGoVersion is the version of protobuf.
	// renovate: datasource=go depName=google.golang.org/protobuf/cmd/protoc-gen-go
	ProtobufGoVersion = "v1.36.12"
	// ProtobufTSGatewayVersion is the version of protoc-gen-grpc-gateway-ts.
	// renovate: datasource=go depName=github.com/siderolabs/protoc-gen-grpc-gateway-ts
	ProtobufTSGatewayVersion = "v1.4.1"
	// ReleaseActionVersion is the version of release github action.
	// renovate: datasource=github-tags depName=softprops/action-gh-release
	ReleaseActionVersion = "v3.0.5"
	ReleaseActionRef     = "88b783939ccdbabad21b9a37510aed7fad5f2e60"
	// SentencesPerLineVersion is the version of sentences-per-line.
	// renovate: datasource=npm depName=sentences-per-line
	SentencesPerLineVersion = "0.5.6"
	// SetupBuildxActionVersion is the version of setup-buildx github action.
	// renovate: datasource=github-tags depName=docker/setup-buildx-action
	SetupBuildxActionVersion = "v4.4.1"
	SetupBuildxActionRef     = "f87e5991a6d7451dcb8d9637bfbc97413f497069"
	// SetupNodeActionVersion is the version of setup-node github action.
	// renovate: datasource=github-tags depName=actions/setup-node
	SetupNodeActionVersion = "v7.2.0"
	SetupNodeActionRef     = "8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce"
	// ChromaticActionVersion is the version of the chromaui/action github action.
	// renovate: datasource=github-tags depName=chromaui/action
	ChromaticActionVersion = "v18.18.0"
	ChromaticActionRef     = "b0823bc2fecb087fb3afb5166719089cb4862376"
	// SetupTerraformActionVersion is the version of setup terraform github action.
	// renovate: datasource=github-tags depName=hashicorp/setup-terraform
	SetupTerraformActionVersion = "v4.0.1"
	SetupTerraformActionRef     = "dfe3c3f87815947d99a8997f908cb6525fc44e9e"
	// SyftVersion is the version of syft used for SBOM generation.
	// renovate: datasource=go depName=github.com/anchore/syft
	SyftVersion = "v1.57.2"
	// SlackNotifyActionVersion is the version of slack notify github action.
	// renovate: datasource=github-tags depName=slackapi/slack-github-action
	SlackNotifyActionVersion = "v4.1.0"
	SlackNotifyActionRef     = "0bc3581177d9a0f8d555e07689384b376528e8fa"
	// SystemInfoActionVersion is the version of system info github action.
	// renovate: datasource=github-tags depName=kenchan0130/actions-system-info
	SystemInfoActionVersion = "v1.5.0"
	SystemInfoActionRef     = "ceae9371bdbf9ff80acc78f28f7824a39c9648b3"
	// UploadArtifactActionVersion is the version of upload artifact github action.
	// renovate: datasource=github-tags depName=actions/upload-artifact
	UploadArtifactActionVersion = "v7.0.2"
	UploadArtifactActionRef     = "cf430e030ddbb5b0abf93d22962f4752f3646cd9"
	// VTProtobufVersion is the version of vtprotobuf.
	// renovate: datasource=go depName=github.com/planetscale/vtprotobuf
	VTProtobufVersion = "v0.6.0"
	// StaleActionVersion is the version of stale github action.
	// renovate: datasource=github-tags depName=actions/stale
	StaleActionVersion = "v11.0.0"
	StaleActionRef     = "4391f3da665fdf50b6810c1a66712fb9ba21aa93"
	// LockThreadsActionVersion is the version of lock threads github action.
	// renovate: datasource=github-tags depName=dessant/lock-threads
	LockThreadsActionVersion = "v6.0.2"
	LockThreadsActionRef     = "89ae32b08ed1a541efecbab17912962a5e38981c"
)
