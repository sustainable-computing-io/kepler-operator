# 🚀 Kepler Operator Release Process

This document outlines the automated release workflow for Kepler Operator.

## 📋 Release Workflow Overview

The release process for Kepler Operator is automated through GitHub Actions. When triggered, it handles version updates, image building, and publishing of artifacts.

Before packaging the Helm chart, the release workflow updates its `version` and `appVersion` and sets `operator.image` in `values.yaml` to the operator image built for that release. It runs `make helm-validate` to check the chart, including that the default operator image tag matches the chart version. The existing version-update PR includes these Helm changes.

## 📦 OLM Bundles

`make bundle` generates two bundles from `config/manifests`:

| Bundle | Platform | Catalog |
|--------|----------|---------|
| `bundle/openshift` | OpenShift | [community-operators-prod](https://github.com/redhat-openshift-ecosystem/community-operators-prod) |
| `bundle/community` | Kubernetes | [OperatorHub.io](https://github.com/k8s-operatorhub/community-operators) |

The release workflow updates both, but builds and pushes an image only for `bundle/openshift`. OperatorHub.io builds its own image.

To publish a release on OperatorHub.io, check out its tag and:

1. Test the bundle on a Kubernetes cluster with OLM:

   ```bash
   BUNDLE_IMG=quay.io/your-registry/kepler-operator-bundle:community
   sed 's|bundle/openshift|bundle/community|' bundle.Dockerfile | docker build -t "$BUNDLE_IMG" -f - .
   docker push "$BUNDLE_IMG"
   operator-sdk run bundle "$BUNDLE_IMG" --namespace operators
   ```

2. Open a pull request in `k8s-operatorhub/community-operators` that adds the contents of `bundle/community` as `operators/kepler-operator/<version>`.

## ⚠️ Important Notes

- Ensure you have proper permissions to trigger the release workflow
- Double-check the new version and which old operator version to be replaced before triggering the release
- Images are pushed to Quay.io registry, ensure credentials are properly configured in GitHub Secrets
- After release, verify that:
  - Images are available in the registry
  - GitHub Release is created with proper tags
  - Pull Request for version and bundle updates is created and merged

![Release Workflow Diagram](assets/release.png)
