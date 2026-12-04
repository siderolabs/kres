// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package common

import (
	"github.com/siderolabs/kres/internal/output/makefile"
)

// DockerRunSELinuxOpt lets a `docker run` container read the bind-mounted source tree on SELinux hosts.
//
// Without it the container runs as container_t and cannot read files labeled user_home_t. Relabeling with `:z`
// would instead change the labels of the checkout and the shared git directory on disk.
const DockerRunSELinuxOpt = "--security-opt label=disable"

// dockerRunUserVariable is the Makefile variable with the `docker run` user mapping for containers writing to the
// source tree.
//
// With a rootful daemon, the container runs as the invoking user so that written files are owned by them. With a
// rootless daemon, container root already maps to the invoking user, while `--user $(id -u)` would map to a
// subordinate uid that cannot write to the checkout, so the variable is empty.
const dockerRunUserVariable = "DOCKER_RUN_USER"

// DockerRunUserRef is the Makefile reference to the variable, to be inserted into `docker run` arguments.
const DockerRunUserRef = "$(" + dockerRunUserVariable + ")"

// DeclareDockerRunUser declares the variable in the common variable group (no-op if already declared).
//
// The variable is recursive, so `docker info` only runs when a target using it is executed.
func DeclareDockerRunUser(output *makefile.Output) {
	output.VariableGroup(makefile.VariableGroupCommon).
		Variable(makefile.RecursiveVariable(
			dockerRunUserVariable,
			`$(shell docker info --format '{{.SecurityOptions}}' 2>/dev/null | grep -q name=rootless || echo --user $$(id -u):$$(id -g))`,
		))
}
