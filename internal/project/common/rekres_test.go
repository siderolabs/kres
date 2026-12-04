// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package common_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/kres/internal/output/makefile"
	"github.com/siderolabs/kres/internal/project/common"
	"github.com/siderolabs/kres/internal/project/meta"
)

func TestReKresInterfaces(t *testing.T) {
	assert.Implements(t, (*makefile.Compiler)(nil), new(common.ReKres))
}

func TestReKresDockerRun(t *testing.T) {
	output := makefile.NewOutput()

	require.NoError(t, common.NewReKres(&meta.Options{}).CompileMakefile(output))

	var buf bytes.Buffer

	require.NoError(t, output.GenerateFile("Makefile", &buf))

	rendered := buf.String()

	assert.Contains(t, rendered,
		"DOCKER_RUN_USER = $(shell docker info --format '{{.SecurityOptions}}' 2>/dev/null | grep -q name=rootless || echo --user $$(id -u):$$(id -g))\n")
	assert.Contains(t, rendered,
		"@docker run --rm --net=host --security-opt label=disable $(DOCKER_RUN_USER) -v $(PWD):/src $(GIT_COMMON_DIR_MOUNT) -w /src -e GITHUB_TOKEN $(KRES_IMAGE)\n")
	assert.NotContains(t, rendered, "--user $(shell id -u)")
}
