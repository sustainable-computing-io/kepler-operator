# Customizing Operator-Managed Resources with Server-Side Apply

Kepler Operator creates its resources with
[Server-Side Apply](https://kubernetes.io/docs/reference/using-api/server-side-apply/)
(SSA). This guide explains which fields the operator owns, which changes you can
safely make to the resources it creates, and which changes it reverts.

## How the Operator Applies Resources

When you create a `PowerMonitor`, the operator creates these resources and keeps
them in sync with it:

| Kind | Namespace | Name |
|---|---|---|
| Namespace | - | `power-monitor` |
| ServiceAccount, ConfigMap, Service, DaemonSet | `power-monitor` | `power-monitor` |
| ClusterRole, ClusterRoleBinding | - | `power-monitor` |
| ServiceMonitor (if the Prometheus Operator CRDs are installed) | `power-monitor` | `power-monitor` |

The operator applies every resource with:

- field manager **`kepler-operator`**
- **forced ownership**: if another field manager owns a field the operator sets,
  the operator takes the field back and its value wins

The operator re-applies all of its resources each time it reconciles. A change
to the DaemonSet or to the spec of the ServiceMonitor triggers a reconciliation,
so changes to fields the operator owns there are reverted almost immediately.
Changes to the other resources are reverted at the next reconciliation, for
example when you change the `PowerMonitor`.

Server-side apply tracks an owner for every field. The operator owns only the
fields it sets, so you can add other fields and they persist when the operator
reconciles.

## What You Can and Cannot Change

| Change | Result |
|---|---|
| Add an annotation or label to an operator-managed resource | Kept |
| Add an environment variable or volume mount to the `power-monitor` container | Kept |
| Change a field the operator sets (for example `hostPID`, the image, or one of its labels) | Reverted |
| Add a toleration or a `nodeSelector` entry to the DaemonSet | Rejected with a conflict, or reverted if forced. Use the `PowerMonitor` spec instead |
| Edit a key the operator sets in the `power-monitor` ConfigMap | Reverted at the next reconciliation. Use `additionalConfigMaps` instead |

### Atomic Fields

Some Kubernetes fields are *atomic*: a single field manager owns the whole
value, not each entry. In the DaemonSet pod template, `tolerations` and
`nodeSelector` are atomic, and the operator sets both. You cannot add one
toleration or one node selector entry next to the operator's. Configure them in
the `PowerMonitor` instead:

```yaml
apiVersion: kepler.system.sustainable.computing.io/v1alpha1
kind: PowerMonitor
metadata:
  name: power-monitor
spec:
  kepler:
    deployment:
      nodeSelector:
        kubernetes.io/os: linux
        example.com/power-monitoring: "enabled"
      tolerations:
        - operator: Exists
```

Lists with a key, such as `containers`, `env` and `volumes`, are not atomic.
Each entry can have its own field manager, which is why you can add an
environment variable to the operator's container.

### Kepler Configuration

The operator generates the `power-monitor` ConfigMap from the `PowerMonitor`
spec and reverts edits to the keys it sets. To change Kepler settings that the
`PowerMonitor` spec does not expose, create your own ConfigMap with a
`config.yaml` key in the `power-monitor` namespace and reference it from
`spec.kepler.config.additionalConfigMaps`. The operator merges it into the
generated configuration.

> **Note:** the operator owns the `power-monitor` namespace. Deleting the
> `PowerMonitor` deletes the namespace and everything in it, including
> ConfigMaps you created there. Keep your ConfigMap manifests in version
> control so that you can recreate them.

## Example: Adding Your Own Fields

The examples use the field manager name `platform-team`. Use a name that
identifies you or your tool, and use the same name every time.

### 1. See Who Owns What

`kubectl` hides managed fields by default. List the field managers of the
DaemonSet:

```bash
kubectl get daemonset power-monitor -n power-monitor --show-managed-fields \
  -o jsonpath='{range .metadata.managedFields[*]}{.manager}{"\t"}{.operation}{"\n"}{end}'
```

```text
kepler-operator          Apply
kube-controller-manager  Update
```

To see the fields each manager owns, view the whole `managedFields` list:

```bash
kubectl get daemonset power-monitor -n power-monitor --show-managed-fields -o yaml
```

### 2. Add an Annotation and an Environment Variable

Create `power-monitor-customizations.yaml`:

```yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: power-monitor
  namespace: power-monitor
  annotations:
    example.com/owner: platform-team
spec:
  template:
    spec:
      containers:
        - name: power-monitor
          env:
            - name: EXAMPLE_SETTING
              value: "1"
```

Apply it with your own field manager:

```bash
kubectl apply --server-side --field-manager=platform-team \
  -f power-monitor-customizations.yaml
```

Your annotation and environment variable stay in place when the operator
reconciles, including after you change the `PowerMonitor`. The managed fields
now list `platform-team` with operation `Apply`.

Adding an environment variable changes the pod template, so the DaemonSet rolls
out new Kepler pods.

### 3. Remove Your Fields

Server-side apply removes fields that you owned and no longer send. To remove
the environment variable but keep the annotation, apply the manifest again
without the `env` entry:

```yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: power-monitor
  namespace: power-monitor
  annotations:
    example.com/owner: platform-team
```

```bash
kubectl apply --server-side --field-manager=platform-team \
  -f power-monitor-customizations.yaml
```

Always send every field you want to keep. A manifest that leaves a field out
removes it.

### 4. Conflicts with Operator Fields

If your manifest sets a field the operator owns to a different value, the API
server rejects the apply:

```text
error: Apply failed with 1 conflict: conflict with "kepler-operator": .spec.template.spec.tolerations
```

Do not resolve these conflicts with `--force-conflicts`. The apply succeeds,
but the operator forces ownership back on its next reconciliation and restores
its own value. Change the `PowerMonitor` instead, or leave the field out of your
manifest.

## Client-Side Changes

`kubectl edit`, `kubectl patch`, `kubectl annotate` and `kubectl label` also
record a field manager, with operation `Update`. The same rules apply. Changes
to fields the operator does not set are kept, and changes to fields it sets are
reverted.

Prefer server-side apply with your own field manager. It makes your changes
visible in `managedFields`, reports conflicts before you overwrite an operator
field, and lets you remove your changes by applying again.

## Further Reading

- [Server-Side Apply](https://kubernetes.io/docs/reference/using-api/server-side-apply/) in the Kubernetes documentation
- [Merge strategy](https://kubernetes.io/docs/reference/using-api/server-side-apply/#merge-strategy) for how atomic and keyed fields are merged
- [PowerMonitor API reference](../reference/api.md)
