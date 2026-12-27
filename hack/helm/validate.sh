#!/usr/bin/env bash
# Copyright 2025 The Kepler Contributors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

set -euo pipefail

PROJECT_ROOT="$(git rev-parse --show-toplevel)"
declare -r PROJECT_ROOT
declare -r TMP_DIR="$PROJECT_ROOT/tmp"
declare -r BIN_DIR="$TMP_DIR/bin"

declare -r HELM_CHART_DIR="$PROJECT_ROOT/manifests/helm/kepler-operator"
declare -r CRD_SOURCE_DIR="$PROJECT_ROOT/config/crd/bases"
declare -r CRD_DEST_DIR="$HELM_CHART_DIR/crds"

# Image versions for validation
declare OPERATOR_IMAGE="${OPERATOR_IMAGE:-quay.io/sustainable_computing_io/kepler-operator:0.21.0}"
declare KEPLER_IMAGE="${KEPLER_IMAGE:-quay.io/sustainable_computing_io/kepler:latest}"
declare KUBE_RBAC_PROXY_IMAGE="${KUBE_RBAC_PROXY_IMAGE:-quay.io/brancz/kube-rbac-proxy:v0.18.1}"

# shellcheck source=hack/utils.bash
source "$PROJECT_ROOT/hack/utils.bash"

# Render Helm templates with standard test values
render_helm_template() {
	helm template kepler-operator "$HELM_CHART_DIR" \
		--namespace kepler-operator \
		--set operator.image="$OPERATOR_IMAGE" \
		--set kepler.image="$KEPLER_IMAGE" \
		--set kube-rbac-proxy.image="$KUBE_RBAC_PROXY_IMAGE" \
		--set metrics.serviceMonitor.enabled=true
}

# Validate Helm chart syntax
validate_helm_syntax() {
	info "Validating Helm chart syntax..."

	helm lint "$HELM_CHART_DIR" >/dev/null 2>&1 || {
		fail "Helm chart syntax validation failed"
		helm lint "$HELM_CHART_DIR"
		return 1

	}
	ok "Helm chart syntax is valid"
	return 0
}

# Validate that templates render successfully
validate_helm_template() {
	info "Validating Helm templates render successfully..."

	render_helm_template >/dev/null 2>&1 || {
		fail "Helm template rendering failed"
		render_helm_template
		return 1
	}
	ok "Helm templates render successfully"
	return 0
}

ensure_all_tools() {
	info "Ensuring tools are installed"
	"$PROJECT_ROOT/hack/tools.sh" helm
	"$PROJECT_ROOT/hack/tools.sh" yq
}

# Check the chart's default image without the overrides used by other checks.
validate_operator_image_version() {
	info "Validating default operator image version..."

	local chart_version operator_image
	chart_version=$(yq -er '.version' "$HELM_CHART_DIR/Chart.yaml")
	operator_image=$(helm template kepler-operator "$HELM_CHART_DIR" \
		--namespace kepler-operator \
		--show-only templates/deployment.yaml |
		yq -er '.spec.template.spec.containers[] | select(.name == "manager") | .image')

	[[ "$operator_image" == *":$chart_version" ]] || {
		fail "Default operator image $operator_image must use chart version tag $chart_version"
		return 1
	}
	ok "Default operator image matches chart version"
	return 0
}

# Without webhooks the chart must not need cert-manager, and the operator must
# not start the webhook server, because it has no certificate.
validate_webhooks_disabled() {
	info "Validating chart with webhooks disabled..."

	local rendered enable_webhooks
	rendered=$(helm template kepler-operator "$HELM_CHART_DIR" \
		--namespace kepler-operator \
		--set webhooks.enabled=false)

	! grep -q "^apiVersion: cert-manager.io/" <<<"$rendered" || {
		fail "cert-manager resources are rendered although webhooks are disabled"
		return 1
	}

	enable_webhooks=$(yq -r 'select(.kind == "Deployment") |
		.spec.template.spec.containers[] | select(.name == "manager") |
		.env[] | select(.name == "ENABLE_WEBHOOKS") | .value' <<<"$rendered")
	[[ "$enable_webhooks" == "false" ]] || {
		fail "ENABLE_WEBHOOKS is not false although webhooks are disabled"
		return 1
	}
	ok "Chart does not need cert-manager when webhooks are disabled"
	return 0
}

# Validate CRD sync status
validate_crd_sync() {
	info "Validating CRD sync status..."
	local all_synced=true

	for crd_file in "$CRD_SOURCE_DIR"/*.yaml; do
		local crd_name
		crd_name=$(basename "$crd_file")
		local dest_file="$CRD_DEST_DIR/$crd_name"

		[[ -f "$dest_file" ]] || {
			fail "CRD $crd_name not found in Helm chart crds/ directory"
			all_synced=false
			continue
		}

		diff -q "$crd_file" "$dest_file" >/dev/null 2>&1 || {
			fail "CRD $crd_name is out of sync. Run 'make helm-sync-crds' to sync."
			all_synced=false
			continue
		}
	done

	[[ "$all_synced" == "true" ]] || return 1
	ok "All CRDs are synced"
	return 0
}

# Validate that all expected resources are present
validate_resources() {
	info "Validating expected resources are present..."
	local expected_resources=(
		"ServiceAccount"
		"Role"
		"ClusterRole"
		"RoleBinding"
		"ClusterRoleBinding"
		"Service"
		"Deployment"
		"Certificate"
		"Issuer"
		"MutatingWebhookConfiguration"
		"ValidatingWebhookConfiguration"
		"ServiceMonitor"
	)

	local rendered
	rendered=$(render_helm_template)

	local all_found=true
	for resource in "${expected_resources[@]}"; do
		echo "$rendered" | grep -q "^kind: $resource$" || {
			fail "Expected resource $resource not found in rendered templates"
			all_found=false
		}
	done

	[[ "$all_found" == "true" ]] || return 1
	ok "All expected resources are present"
	return 0
}

main() {
	info "Starting Helm chart validation..."

	cd "$PROJECT_ROOT"
	export PATH="$BIN_DIR:$PATH"
	mkdir -p "${TMP_DIR}"
	ensure_all_tools

	validate_helm_syntax
	validate_helm_template
	validate_operator_image_version
	validate_webhooks_disabled
	validate_crd_sync
	validate_resources

	ok "Helm chart validation completed successfully"
}

main "$@"
