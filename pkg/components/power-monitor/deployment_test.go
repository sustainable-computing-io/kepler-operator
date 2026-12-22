// SPDX-FileCopyrightText: 2025 The Kepler Authors
// SPDX-License-Identifier: Apache-2.0

package powermonitor

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/cespare/xxhash/v2"
	monv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sustainable.computing.io/kepler-operator/api/v1alpha1"
	"github.com/sustainable.computing.io/kepler-operator/internal/config"
	"github.com/sustainable.computing.io/kepler-operator/pkg/components"
	"github.com/sustainable.computing.io/kepler-operator/pkg/utils/k8s"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"k8s.io/apimachinery/pkg/util/intstr"

	"k8s.io/utils/ptr"
)

func TestPowerMonitorNodeSelection(t *testing.T) {
	tt := []struct {
		spec     v1alpha1.PowerMonitorInternalKeplerSpec
		selector map[string]string
		scenario string
	}{
		{
			spec:     v1alpha1.PowerMonitorInternalKeplerSpec{},
			selector: map[string]string{"kubernetes.io/os": "linux"},
			scenario: "default case",
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
					PowerMonitorKeplerDeploymentSpec: v1alpha1.PowerMonitorKeplerDeploymentSpec{
						NodeSelector: map[string]string{"k1": "v1"},
					},
				},
			},
			selector: map[string]string{"k1": "v1", "kubernetes.io/os": "linux"},
			scenario: "user defined node selector",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: tc.spec,
				},
			}
			ds := NewPowerMonitorDaemonSet(components.Full, &pmi)
			actual := k8s.NodeSelectorFromDS(ds)
			assert.Equal(t, actual, tc.selector)
		})
	}
}

func TestPowerMonitorTolerations(t *testing.T) {
	tt := []struct {
		spec        v1alpha1.PowerMonitorInternalKeplerSpec
		tolerations []corev1.Toleration
		scenario    string
	}{{
		spec: v1alpha1.PowerMonitorInternalKeplerSpec{},
		// NOTE: default toleration { "operator": "Exists" } is set by k8s API server (CRD default)
		tolerations: nil,
		scenario:    "default case",
	}, {
		spec: v1alpha1.PowerMonitorInternalKeplerSpec{
			Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
				PowerMonitorKeplerDeploymentSpec: v1alpha1.PowerMonitorKeplerDeploymentSpec{
					Tolerations: []corev1.Toleration{{
						Effect: corev1.TaintEffectNoSchedule, Key: "key1",
					}},
				},
			},
		},
		tolerations: []corev1.Toleration{{
			Effect: corev1.TaintEffectNoSchedule, Key: "key1",
		}},
		scenario: "user defined toleration",
	}}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: tc.spec,
				},
			}
			ds := NewPowerMonitorDaemonSet(components.Full, &pmi)
			actual := k8s.TolerationsFromDS(ds)
			assert.Equal(t, actual, tc.tolerations)
		})
	}
}

func TestPowerMonitorDaemonSet(t *testing.T) {
	tt := []struct {
		spec            v1alpha1.PowerMonitorInternalKeplerSpec
		hostPID         bool
		exporterCommand []string
		volumeMounts    []corev1.VolumeMount
		volumes         []corev1.Volume
		containers      []string
		scenario        string
		addConfigMap    bool
		configMap       *corev1.ConfigMap
		annotation      map[string]string
	}{
		{
			spec:    v1alpha1.PowerMonitorInternalKeplerSpec{},
			hostPID: true,
			exporterCommand: []string{
				"/usr/bin/kepler",
				fmt.Sprintf("--config.file=%s", filepath.Join(KeplerConfigMapPath, KeplerConfigFile)),
				"--kube.enable",
				"--kube.node-name=$(NODE_NAME)",
				fmt.Sprintf("--web.listen-address=0.0.0.0:%d", PowerMonitorDSPort),
			},
			volumeMounts: []corev1.VolumeMount{
				{Name: "sysfs", MountPath: SysFSMountPath, ReadOnly: true},
				{Name: "procfs", MountPath: ProcFSMountPath, ReadOnly: true},
				{Name: "cfm", MountPath: KeplerConfigMapPath},
			},
			volumes: []corev1.Volume{
				k8s.VolumeFromHost("sysfs", "/sys"),
				k8s.VolumeFromHost("procfs", "/proc"),
				k8s.VolumeFromConfigMap("cfm", "power-monitor-internal"),
			},
			containers: []string{"power-monitor-internal"},
			scenario:   "default case",
		},
		{
			spec:    v1alpha1.PowerMonitorInternalKeplerSpec{},
			hostPID: true,
			exporterCommand: []string{
				"/usr/bin/kepler",
				fmt.Sprintf("--config.file=%s", filepath.Join(KeplerConfigMapPath, KeplerConfigFile)),
				"--kube.enable",
				"--kube.node-name=$(NODE_NAME)",
				fmt.Sprintf("--web.listen-address=0.0.0.0:%d", PowerMonitorDSPort),
			},
			volumeMounts: []corev1.VolumeMount{
				{Name: "sysfs", MountPath: SysFSMountPath, ReadOnly: true},
				{Name: "procfs", MountPath: ProcFSMountPath, ReadOnly: true},
				{Name: "cfm", MountPath: KeplerConfigMapPath},
			},
			volumes: []corev1.Volume{
				k8s.VolumeFromHost("sysfs", "/sys"),
				k8s.VolumeFromHost("procfs", "/proc"),
				k8s.VolumeFromConfigMap("cfm", "power-monitor-internal"),
			},
			containers:   []string{"power-monitor-internal"},
			addConfigMap: true,
			configMap: &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Data: map[string]string{
					KeplerConfigFile: "test-config-content",
				},
			},
			annotation: map[string]string{
				ConfigMapHashAnnotation + "-power-monitor-internal": "123",
			},
			scenario: "configmap case",
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
					PowerMonitorKeplerDeploymentSpec: v1alpha1.PowerMonitorKeplerDeploymentSpec{
						Security: v1alpha1.PowerMonitorKeplerDeploymentSecuritySpec{
							Mode: v1alpha1.SecurityModeRBAC,
						},
					},
				},
			},
			hostPID: true,
			exporterCommand: []string{
				"/usr/bin/kepler",
				fmt.Sprintf("--config.file=%s", filepath.Join(KeplerConfigMapPath, KeplerConfigFile)),
				"--kube.enable",
				"--kube.node-name=$(NODE_NAME)",
				fmt.Sprintf("--web.listen-address=127.0.0.1:%d", PowerMonitorDSPort),
			},
			volumeMounts: []corev1.VolumeMount{
				{Name: "sysfs", MountPath: SysFSMountPath, ReadOnly: true},
				{Name: "procfs", MountPath: ProcFSMountPath, ReadOnly: true},
				{Name: "cfm", MountPath: KeplerConfigMapPath},
			},
			volumes: []corev1.Volume{
				k8s.VolumeFromHost("sysfs", "/sys"),
				k8s.VolumeFromHost("procfs", "/proc"),
				k8s.VolumeFromConfigMap("cfm", "power-monitor-internal"),
				k8s.VolumeFromSecret(SecretTLSCertName, SecretTLSCertName),
				k8s.VolumeFromSecret(SecretKubeRBACProxyConfigName, SecretKubeRBACProxyConfigName),
			},
			containers: []string{"power-monitor-internal", KubeRBACProxyContainerName},
			scenario:   "rbac case",
		},
	}
	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: tc.spec,
				},
			}
			ds := NewPowerMonitorDaemonSet(components.Full, &pmi)
			if tc.addConfigMap {
				err := AnnotateWithConfigMapHash(&ds.Spec.Template.ObjectMeta, tc.configMap, ConfigMapHashAnnotation, KeplerConfigFile)
				assert.NoError(t, err)
			}

			actualHostPID := k8s.HostPIDFromDS(ds)
			assert.Equal(t, tc.hostPID, actualHostPID)

			actualExporterCommand := k8s.CommandFromDS(ds, 0)
			assert.Equal(t, tc.exporterCommand, actualExporterCommand)

			actualVolumeMounts := k8s.VolumeMountsFromDS(ds, 0)
			assert.Equal(t, tc.volumeMounts, actualVolumeMounts)

			actualVolumes := k8s.VolumesFromDS(ds)
			assert.Equal(t, tc.volumes, actualVolumes)

			actualContainers := k8s.ContainerNamesFromDS(ds)
			assert.Equal(t, tc.containers, actualContainers)

			if tc.addConfigMap {
				actualAnnotation := k8s.AnnotationFromDS(ds)
				assert.Contains(t, actualAnnotation, ConfigMapHashAnnotation+"-power-monitor-internal")
			}
		})
	}
}

func TestPowerMonitorKeplerContainerSecurityContext(t *testing.T) {
	expected := &corev1.SecurityContext{
		Privileged:               ptr.To(false),
		AllowPrivilegeEscalation: ptr.To(false),
		ReadOnlyRootFilesystem:   ptr.To(true),
		Capabilities: &corev1.Capabilities{
			Drop: []corev1.Capability{"ALL"},
			Add:  []corev1.Capability{"SYS_PTRACE"},
		},
		// securityContext.appArmorProfile must stay unset: the field only exists in
		// Kubernetes 1.30+ and server-side apply rejects it on older clusters.
	}

	tt := []struct {
		scenario string
		mode     v1alpha1.SecurityMode
	}{
		{scenario: "default security mode", mode: v1alpha1.SecurityModeNone},
		{scenario: "rbac security mode", mode: v1alpha1.SecurityModeRBAC},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{Name: "power-monitor-internal"},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
							PowerMonitorKeplerDeploymentSpec: v1alpha1.PowerMonitorKeplerDeploymentSpec{
								Security: v1alpha1.PowerMonitorKeplerDeploymentSecuritySpec{
									Mode: tc.mode,
								},
							},
						},
					},
				},
			}
			ds := NewPowerMonitorDaemonSet(components.Full, &pmi)
			containers := ds.Spec.Template.Spec.Containers
			require.NotEmpty(t, containers)
			assert.Equal(t, pmi.DaemonsetName(), containers[0].Name)
			assert.Equal(t, expected, containers[0].SecurityContext)

			// AppArmor is unconfined via the pod annotation for the Kepler container only.
			assert.Equal(t,
				map[string]string{
					"container.apparmor.security.beta.kubernetes.io/" + pmi.DaemonsetName(): "unconfined",
				},
				ds.Spec.Template.Annotations)
		})
	}
}

func TestPowerMonitorClusterRole(t *testing.T) {
	tt := []struct {
		spec     v1alpha1.PowerMonitorInternalKeplerSpec
		rules    []rbacv1.PolicyRule
		scenario string
	}{
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{},
			rules: []rbacv1.PolicyRule{{
				APIGroups: []string{""},
				Resources: []string{"nodes", "nodes/metrics", "nodes/proxy", "nodes/stats", "pods"},
				Verbs:     []string{"get", "watch", "list"},
			}},
			scenario: "default case",
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
					PowerMonitorKeplerDeploymentSpec: v1alpha1.PowerMonitorKeplerDeploymentSpec{
						Security: v1alpha1.PowerMonitorKeplerDeploymentSecuritySpec{
							Mode: v1alpha1.SecurityModeRBAC,
						},
					},
				},
			},
			rules: []rbacv1.PolicyRule{
				{
					APIGroups: []string{""},
					Resources: []string{"nodes", "nodes/metrics", "nodes/proxy", "nodes/stats", "pods"},
					Verbs:     []string{"get", "watch", "list"},
				},
				{
					APIGroups: []string{"authentication.k8s.io"},
					Resources: []string{"tokenreviews"},
					Verbs:     []string{"create"},
				},
				{
					APIGroups: []string{"authorization.k8s.io"},
					Resources: []string{"subjectaccessreviews"},
					Verbs:     []string{"create"},
				},
			},
			scenario: "rbac case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: tc.spec,
				},
			}
			cr := NewPowerMonitorClusterRole(components.Full, &pmi)
			assert.Equal(t, tc.rules, cr.Rules)
		})
	}
}

func TestPowerMonitorClusterRoleBinding(t *testing.T) {
	tt := []struct {
		name      string
		namespace string
		roleRef   rbacv1.RoleRef
		subjects  []rbacv1.Subject
		scenario  string
	}{
		{
			name:      "power-monitor-internal",
			namespace: "power-monitor-internal",
			roleRef: rbacv1.RoleRef{
				APIGroup: "rbac.authorization.k8s.io",
				Kind:     "ClusterRole",
				Name:     "power-monitor-internal",
			},
			subjects: []rbacv1.Subject{{
				Kind:      "ServiceAccount",
				Name:      "power-monitor-internal",
				Namespace: "power-monitor-internal",
			}},
			scenario: "default case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: tc.name,
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
							Namespace: tc.namespace,
						},
					},
				},
			}
			crb := NewPowerMonitorClusterRoleBinding(components.Full, &pmi)
			assert.Equal(t, tc.name, crb.Name)
			assert.Equal(t, tc.roleRef, crb.RoleRef)
			assert.Equal(t, tc.subjects, crb.Subjects)
		})
	}
}

func TestSCCAllows(t *testing.T) {
	tt := []struct {
		sccAllows k8s.SCCAllows
		scenario  string
	}{
		{
			sccAllows: k8s.SCCAllows{
				AllowPrivilegedContainer: false,
				AllowHostDirVolumePlugin: true,
				AllowHostIPC:             false,
				AllowHostNetwork:         false,
				AllowHostPID:             true,
				AllowHostPorts:           false,
			},
			scenario: "default case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
			}
			actual := k8s.AllowsFromSCC(NewPowerMonitorSCC(components.Full, &pmi))
			assert.Equal(t, actual, tc.sccAllows)
		})
	}
}

func TestPowerMonitorService(t *testing.T) {
	tt := []struct {
		spec        v1alpha1.PowerMonitorInternalKeplerSpec
		podSelector k8s.StringMap
		port        int
		portName    string
		targetPort  intstr.IntOrString
		annotations map[string]string
		scenario    string
	}{
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{},
			podSelector: k8s.StringMap{
				"app.kubernetes.io/name":                     "power-monitor-exporter",
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			port:       PowerMonitorDSPort,
			portName:   PowerMonitorServicePortName,
			targetPort: intstr.FromInt(PowerMonitorDSPort),
			scenario:   "default case",
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
					PowerMonitorKeplerDeploymentSpec: v1alpha1.PowerMonitorKeplerDeploymentSpec{
						Security: v1alpha1.PowerMonitorKeplerDeploymentSecuritySpec{
							Mode: v1alpha1.SecurityModeRBAC,
						},
					},
				},
			},
			podSelector: k8s.StringMap{
				"app.kubernetes.io/name":                     "power-monitor-exporter",
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			port:       SecurePort,
			portName:   SecurePortName,
			targetPort: intstr.FromString(SecurePortName),
			annotations: map[string]string{
				"service.beta.openshift.io/serving-cert-secret-name": SecretTLSCertName,
			},
			scenario: "rbac case",
		},
	}
	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: tc.spec,
				},
			}
			s := NewPowerMonitorService(&pmi)
			actualPodSelector := s.Spec.Selector
			assert.Equal(t, tc.podSelector.ToMap(), actualPodSelector)

			actualPorts := k8s.PortsFromService(s)
			assert.Equal(t, len(actualPorts), 1)
			assert.Equal(t, int(actualPorts[0].Port), tc.port)
			assert.Equal(t, actualPorts[0].Name, tc.portName)
			assert.Equal(t, tc.targetPort, actualPorts[0].TargetPort)
			if tc.scenario == "rbac case" {
				assert.Contains(t, s.Annotations, "service.beta.openshift.io/serving-cert-secret-name")
				assert.Equal(t, s.Annotations["service.beta.openshift.io/serving-cert-secret-name"], SecretTLSCertName)
			} else {
				assert.NotContains(t, s.Annotations, "service.beta.openshift.io/serving-cert-secret-name")
			}
		})
	}
}

func TestPowerMonitorConfigMap(t *testing.T) {
	tt := []struct {
		spec           v1alpha1.PowerMonitorInternalKeplerSpec
		labels         k8s.StringMap
		logLevel       string
		configFileName string
		scenario       string
		validateConfig func(*testing.T, string, string) // function to validate config content
	}{
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
					LogLevel: "info",
				},
			},
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			logLevel:       "info",
			configFileName: KeplerConfigFile,
			scenario:       "default case",
			validateConfig: func(t *testing.T, configData, configFileName string) {
				assert.Contains(t, configData, "- node")
				assert.Contains(t, configData, "- pod")
			},
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
					LogLevel: "debug",
				},
			},
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			logLevel:       "debug",
			configFileName: KeplerConfigFile,
			scenario:       "debug case",
			validateConfig: func(t *testing.T, configData, configFileName string) {
				// For debug case, just verify it has default metrics levels (node,pod)
				assert.Contains(t, configData, "- node")
				assert.Contains(t, configData, "- pod")
			},
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
					LogLevel:     "info",
					MetricLevels: []string{"node", "process"},
				},
			},
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			logLevel:       "info",
			configFileName: KeplerConfigFile,
			scenario:       "metrics level node and process case",
			validateConfig: func(t *testing.T, configData, configFileName string) {
				assert.Contains(t, configData, "- node")
				assert.Contains(t, configData, "- process")
			},
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
					LogLevel:     "info",
					MetricLevels: []string{"node", "process", "container", "vm", "pod"},
				},
			},
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			logLevel:       "info",
			configFileName: KeplerConfigFile,
			scenario:       "metrics level all case",
			validateConfig: func(t *testing.T, configData, configFileName string) {
				assert.Contains(t, configData, "- node")
				assert.Contains(t, configData, "- process")
				assert.Contains(t, configData, "- container")
				assert.Contains(t, configData, "- vm")
				assert.Contains(t, configData, "- pod")
			},
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
					LogLevel:  "info",
					Staleness: &metav1.Duration{Duration: 2 * time.Second},
				},
			},
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			logLevel:       "info",
			configFileName: KeplerConfigFile,
			scenario:       "staleness 2s case",
			validateConfig: func(t *testing.T, configData, configFileName string) {
				assert.Contains(t, configData, "staleness: 2s")
			},
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
					LogLevel:   "info",
					SampleRate: &metav1.Duration{Duration: 10 * time.Second},
				},
			},
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			logLevel:       "info",
			configFileName: KeplerConfigFile,
			scenario:       "sample rate 10s case",
			validateConfig: func(t *testing.T, configData, configFileName string) {
				assert.Contains(t, configData, "interval: 10s")
			},
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
					LogLevel:      "info",
					MaxTerminated: ptr.To[int32](1000),
				},
			},
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			logLevel:       "info",
			configFileName: KeplerConfigFile,
			scenario:       "max terminated 1000 case",
			validateConfig: func(t *testing.T, configData, configFileName string) {
				assert.Contains(t, configData, "maxTerminated: 1000")
			},
		},
	}
	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: tc.spec,
				},
			}
			cm, err := NewPowerMonitorConfigMap(components.Full, &pmi)
			assert.NoError(t, err)

			actualLabels := k8s.LabelsFromConfigMap(cm)
			assert.Equal(t, tc.labels.ToMap(), actualLabels)

			actualData := k8s.DataFromConfigMap(cm)
			assert.Contains(t, actualData, tc.configFileName)
			assert.Contains(t, actualData[tc.configFileName], tc.logLevel)

			// Use the test case specific validation function
			if tc.validateConfig != nil {
				tc.validateConfig(t, actualData[tc.configFileName], tc.configFileName)
			}
		})
	}
}

func TestPowerMonitorDashboards(t *testing.T) {
	tt := []struct {
		createDashboard    func(d components.Detail) *corev1.ConfigMap
		labels             k8s.StringMap
		dashboardName      string
		dashboardNamespace string
		cmKey              string
		scenario           string
	}{
		{
			createDashboard: NewPowerMonitorInfoDashboard,
			labels: k8s.StringMap{
				"console.openshift.io/dashboard": "true",
				"app.kubernetes.io/managed-by":   "kepler-operator",
			},
			dashboardName:      OverviewDashboardName,
			dashboardNamespace: DashboardNs,
			cmKey:              fmt.Sprintf("%s.json", OverviewDashboardName),
			scenario:           "overview dashboard case",
		},
		{
			createDashboard: NewPowerMonitorNamespaceInfoDashboard,
			labels: k8s.StringMap{
				"console.openshift.io/dashboard": "true",
				"app.kubernetes.io/managed-by":   "kepler-operator",
			},
			dashboardName:      NamespaceInfoDashboardName,
			dashboardNamespace: DashboardNs,
			cmKey:              fmt.Sprintf("%s.json", NamespaceInfoDashboardName),
			scenario:           "namespace info dashboard case",
		},
	}
	for _, tc := range tt {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			dashboard := tc.createDashboard(components.Full)

			actualName := dashboard.Name
			assert.Equal(t, tc.dashboardName, actualName)

			actualNamespace := dashboard.Namespace
			assert.Equal(t, tc.dashboardNamespace, actualNamespace)

			actualLabels := k8s.LabelsFromConfigMap(dashboard)
			assert.Equal(t, tc.labels.ToMap(), actualLabels)

			actualData := k8s.DataFromConfigMap(dashboard)

			assert.Contains(t, actualData, tc.cmKey)
			assert.Equal(t, actualData[tc.cmKey], readDashboardJSON(t, tc.cmKey))
		})
	}
}

func readDashboardJSON(t *testing.T, jsonFilename string) string {
	_, f, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to get filepath")
	}
	path := filepath.Join(filepath.Dir(f), "assets", "dashboards", jsonFilename)
	dashboardData, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read dashboard file %s: %v", jsonFilename, err)
	}
	return string(dashboardData)
}

func TestKeplerConfig(t *testing.T) {
	t.Run("With default config", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel: "info",
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With debug log level", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel: "debug",
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Log.Level = "debug"
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With additional config", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel: "info",
					},
				},
			},
		}

		additionalConfig := `log:
  level: debug`

		configStr, err := KeplerConfig(pmi, additionalConfig)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr) // PMI spec config takes precedence over additional config
	})

	t.Run("With additional config affecting log format", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel: "info",
					},
				},
			},
		}

		additionalConfig := `log:
  format: json`

		configStr, err := KeplerConfig(pmi, additionalConfig)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Log.Format = "json"
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With invalid additional config", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel: "info",
					},
				},
			},
		}

		invalidConfig := `{[invalid]yaml}`

		configStr, err := KeplerConfig(pmi, invalidConfig)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to build config")
		assert.Empty(t, configStr)
	})

	// Test cases for different MetricLevels configurations
	metricsLevelTests := []struct {
		name          string
		metricLevels  []string
		expectedLevel config.Level
	}{
		{
			name:          "With MetricLevels set to node only",
			metricLevels:  []string{"node"},
			expectedLevel: config.MetricsLevelNode,
		},
		{
			name:          "With MetricLevels set to node and process",
			metricLevels:  []string{"node", "process"},
			expectedLevel: config.MetricsLevelNode | config.MetricsLevelProcess,
		},
		{
			name:          "With MetricLevels set to all",
			metricLevels:  []string{"node", "process", "container", "vm", "pod"},
			expectedLevel: config.MetricsLevelAll,
		},
		{
			name:          "With MetricLevels set to container and VM",
			metricLevels:  []string{"container", "vm"},
			expectedLevel: config.MetricsLevelContainer | config.MetricsLevelVM,
		},
		{
			name:          "With MetricLevels set to pod only",
			metricLevels:  []string{"pod"},
			expectedLevel: config.MetricsLevelPod,
		},
	}

	for _, tc := range metricsLevelTests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pmi := &v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
							LogLevel:     "info",
							MetricLevels: tc.metricLevels,
						},
					},
				},
			}

			configStr, err := KeplerConfig(pmi)

			defaultConfig := config.DefaultConfig()
			defaultConfig.Host.ProcFS = ProcFSMountPath
			defaultConfig.Host.SysFS = SysFSMountPath
			defaultConfig.Exporter.Prometheus.MetricsLevel = tc.expectedLevel

			assert.NoError(t, err)
			assert.Equal(t, defaultConfig.String(), configStr)
		})
	}

	// Test cases for different Staleness configurations
	stalenessTests := []struct {
		name      string
		staleness *metav1.Duration
	}{
		{
			name:      "With Staleness set to 1 second",
			staleness: &metav1.Duration{Duration: 1 * time.Second},
		},
		{
			name:      "With Staleness set to 100 milliseconds",
			staleness: &metav1.Duration{Duration: 100 * time.Millisecond},
		},
		{
			name:      "With Staleness set to 5 seconds",
			staleness: &metav1.Duration{Duration: 5 * time.Second},
		},
		{
			name:      "With Staleness set to 0 (zero value)",
			staleness: &metav1.Duration{Duration: 0},
		},
	}

	for _, tc := range stalenessTests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pmi := &v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
							LogLevel:  "info",
							Staleness: tc.staleness,
						},
					},
				},
			}

			configStr, err := KeplerConfig(pmi)

			defaultConfig := config.DefaultConfig()
			defaultConfig.Host.ProcFS = ProcFSMountPath
			defaultConfig.Host.SysFS = SysFSMountPath
			defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
			defaultConfig.Monitor.Staleness = tc.staleness.Duration

			assert.NoError(t, err)
			assert.Equal(t, defaultConfig.String(), configStr)
		})
	}

	t.Run("With Staleness set to zero (explicit zero value)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:  "info",
						Staleness: &metav1.Duration{Duration: 0}, // Explicit zero value, should use 0
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
		defaultConfig.Monitor.Staleness = 0 // Should use the explicit zero value

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With Staleness not set (nil pointer, default behavior)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:  "info",
						Staleness: nil, // Not set, should use PowerMonitor default
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
		defaultConfig.Monitor.Staleness = 500 * time.Millisecond // Should use PowerMonitor default

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	// Test cases for different SampleRate configurations
	sampleRateTests := []struct {
		name       string
		sampleRate *metav1.Duration
	}{
		{
			name:       "With SampleRate set to 1 second",
			sampleRate: &metav1.Duration{Duration: 1 * time.Second},
		},
		{
			name:       "With SampleRate set to 10 seconds",
			sampleRate: &metav1.Duration{Duration: 10 * time.Second},
		},
		{
			name:       "With SampleRate set to 30 seconds",
			sampleRate: &metav1.Duration{Duration: 30 * time.Second},
		},
		{
			name:       "With SampleRate set to 0 (zero value)",
			sampleRate: &metav1.Duration{Duration: 0},
		},
	}

	for _, tc := range sampleRateTests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pmi := &v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
							LogLevel:   "info",
							SampleRate: tc.sampleRate,
						},
					},
				},
			}

			configStr, err := KeplerConfig(pmi)

			defaultConfig := config.DefaultConfig()
			defaultConfig.Host.ProcFS = ProcFSMountPath
			defaultConfig.Host.SysFS = SysFSMountPath
			defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
			defaultConfig.Monitor.Interval = tc.sampleRate.Duration

			assert.NoError(t, err)
			assert.Equal(t, defaultConfig.String(), configStr)
		})
	}

	t.Run("With SampleRate set to zero (explicit zero value)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:   "info",
						SampleRate: &metav1.Duration{Duration: 0}, // Explicit zero value, should use 0
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
		defaultConfig.Monitor.Interval = 0 // Should use the explicit zero value

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With SampleRate not set (nil pointer, default behavior)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:   "info",
						SampleRate: nil, // Not set, should use PowerMonitor default
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
		defaultConfig.Monitor.Interval = 5 * time.Second // Should use PowerMonitor default

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	// Test cases for different MaxTerminated configurations
	maxTerminatedTests := []struct {
		name          string
		maxTerminated *int32
	}{
		{
			name:          "With MaxTerminated set to 100",
			maxTerminated: ptr.To[int32](100),
		},
		{
			name:          "With MaxTerminated set to 0 (disabled)",
			maxTerminated: ptr.To[int32](0),
		},
		{
			name:          "With MaxTerminated set to -1 (unlimited)",
			maxTerminated: ptr.To[int32](-1),
		},
		{
			name:          "With MaxTerminated set to 2000",
			maxTerminated: ptr.To[int32](2000),
		},
	}

	for _, tc := range maxTerminatedTests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pmi := &v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
							LogLevel:      "info",
							MaxTerminated: tc.maxTerminated,
						},
					},
				},
			}

			configStr, err := KeplerConfig(pmi)

			defaultConfig := config.DefaultConfig()
			defaultConfig.Host.ProcFS = ProcFSMountPath
			defaultConfig.Host.SysFS = SysFSMountPath
			defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
			defaultConfig.Monitor.MaxTerminated = int(*tc.maxTerminated)

			assert.NoError(t, err)
			assert.Equal(t, defaultConfig.String(), configStr)
		})
	}

	t.Run("With MaxTerminated set to nil (default behavior)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:      "info",
						MaxTerminated: nil, // Nil value, should use PowerMonitor default
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
		defaultConfig.Monitor.MaxTerminated = 500 // Should use PowerMonitor default

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With MetricLevels set to nil (default behavior)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:     "info",
						MetricLevels: nil, // Nil/empty value, should use PowerMonitor default
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault // Should use PowerMonitor default

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	// Additional test cases to verify our updated default value behavior
	t.Run("With minimal config (LogLevel only, other defaults)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel: "info", // Must set LogLevel to avoid validation error
						// Other fields not set - should use PowerMonitor defaults
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
		// When no staleness/sample rate is set, should use PowerMonitor defaults (same as config defaults)
		defaultConfig.Monitor.Staleness = 500 * time.Millisecond
		defaultConfig.Monitor.Interval = 5 * time.Second
		defaultConfig.Monitor.MaxTerminated = 500

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With mixed values (staleness 2s, sample rate default)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:  "info",
						Staleness: &metav1.Duration{Duration: 2 * time.Second}, // Explicitly set
						// SampleRate not set, should use default
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
		defaultConfig.Monitor.Staleness = 2 * time.Second // Should use explicitly set value
		defaultConfig.Monitor.Interval = 5 * time.Second  // Should use default since not set

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With mixed values (sample rate 10s, staleness default)", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:   "info",
						SampleRate: &metav1.Duration{Duration: 10 * time.Second}, // Explicitly set
						// Staleness not set, should use default
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault
		defaultConfig.Monitor.Staleness = 500 * time.Millisecond // Should use default since not set
		defaultConfig.Monitor.Interval = 10 * time.Second        // Should use explicitly set value

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With invalid MetricLevels", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel:     "info",
						MetricLevels: []string{"invalid", "unknown"}, // Invalid metric levels
					},
				},
			},
		}

		configStr, err := KeplerConfig(pmi)

		defaultConfig := config.DefaultConfig()
		defaultConfig.Host.ProcFS = ProcFSMountPath
		defaultConfig.Host.SysFS = SysFSMountPath
		defaultConfig.Exporter.Prometheus.MetricsLevel = v1alpha1.MetricsLevelDefault // Should fallback to default due to error

		assert.NoError(t, err)
		assert.Equal(t, defaultConfig.String(), configStr)
	})

	t.Run("With config validation error", func(t *testing.T) {
		pmi := &v1alpha1.PowerMonitorInternal{
			ObjectMeta: metav1.ObjectMeta{
				Name: "power-monitor-internal",
			},
			Spec: v1alpha1.PowerMonitorInternalSpec{
				Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
					Config: v1alpha1.PowerMonitorInternalKeplerConfigSpec{
						LogLevel: "info",
					},
				},
			},
		}

		invalidConfig := `log:
  format: invalid_format` // Invalid log format causes validation error

		configStr, err := KeplerConfig(pmi, invalidConfig)

		expectedConfig := config.DefaultConfig().String()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "invalid log format")
		assert.Equal(t, expectedConfig, configStr)
	})
}

func TestPowerMonitorServiceMonitor(t *testing.T) {
	tt := []struct {
		spec      v1alpha1.PowerMonitorInternalKeplerSpec
		namespace string
		endpoints []monv1.Endpoint
		selector  metav1.LabelSelector
		scenario  string
	}{
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{},
			endpoints: []monv1.Endpoint{{
				Port:   PowerMonitorServicePortName,
				Scheme: ptr.To(monv1.Scheme("http")),
				RelabelConfigs: []monv1.RelabelConfig{{
					Action:      "replace",
					Regex:       ptr.To("(.*)"),
					Replacement: ptr.To("$1"),
					SourceLabels: []monv1.LabelName{
						"__meta_kubernetes_pod_node_name",
					},
					TargetLabel: "instance",
				}},
			}},
			selector: metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app.kubernetes.io/component":                "exporter",
					"operator.sustainable-computing.io/internal": "power-monitor-internal",
					"app.kubernetes.io/part-of":                  "power-monitor-internal",
					"app.kubernetes.io/managed-by":               "kepler-operator",
				},
			},
			scenario: "default case",
		},
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
					PowerMonitorKeplerDeploymentSpec: v1alpha1.PowerMonitorKeplerDeploymentSpec{
						Security: v1alpha1.PowerMonitorKeplerDeploymentSecuritySpec{
							Mode: v1alpha1.SecurityModeRBAC,
						},
					},
					Namespace: "power-monitor-internal",
				},
			},
			endpoints: []monv1.Endpoint{{
				Port:   SecurePortName,
				Scheme: ptr.To(monv1.Scheme("https")),
				RelabelConfigs: []monv1.RelabelConfig{{
					Action:      "replace",
					Regex:       ptr.To("(.*)"),
					Replacement: ptr.To("$1"),
					SourceLabels: []monv1.LabelName{
						"__meta_kubernetes_pod_node_name",
					},
					TargetLabel: "instance",
				}},
				HTTPConfigWithProxyAndTLSFiles: monv1.HTTPConfigWithProxyAndTLSFiles{
					HTTPConfigWithTLSFiles: monv1.HTTPConfigWithTLSFiles{
						HTTPConfigWithoutTLS: monv1.HTTPConfigWithoutTLS{
							Authorization: &monv1.SafeAuthorization{
								Type: "Bearer",
								Credentials: &corev1.SecretKeySelector{
									LocalObjectReference: corev1.LocalObjectReference{
										Name: SecretUWMTokenName,
									},
									Key: ServiceAccountTokenKey,
								},
							},
						},
						TLSConfig: &monv1.TLSConfig{
							SafeTLSConfig: monv1.SafeTLSConfig{
								CA: monv1.SecretOrConfigMap{
									ConfigMap: &corev1.ConfigMapKeySelector{
										LocalObjectReference: corev1.LocalObjectReference{
											Name: PowerMonitorCertsCABundleName,
										},
										Key: "service-ca.crt",
									},
								},
								ServerName: ptr.To("power-monitor-internal.power-monitor-internal.svc"),
							},
						},
					},
				},
			}},
			selector: metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app.kubernetes.io/component":                "exporter",
					"operator.sustainable-computing.io/internal": "power-monitor-internal",
					"app.kubernetes.io/part-of":                  "power-monitor-internal",
					"app.kubernetes.io/managed-by":               "kepler-operator",
				},
			},
			scenario: "rbac case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: tc.spec,
				},
			}
			sm := NewPowerMonitorServiceMonitor(components.Full, &pmi)
			assert.Equal(t, tc.endpoints, sm.Spec.Endpoints)
			assert.Equal(t, tc.selector, sm.Spec.Selector)
		})
	}
}

func TestPowerMonitorCABundleConfigMap(t *testing.T) {
	tt := []struct {
		name        string
		namespace   string
		annotations map[string]string
		scenario    string
	}{
		{
			name:      PowerMonitorCertsCABundleName,
			namespace: "power-monitor-internal",
			annotations: map[string]string{
				"service.beta.openshift.io/inject-cabundle": "true",
			},
			scenario: "tls case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
							Namespace: tc.namespace,
						},
					},
				},
			}
			cm := NewPowerMonitorCABundleConfigMap(components.Full, &pmi)
			assert.Equal(t, tc.name, cm.Name)
			assert.Equal(t, tc.namespace, cm.Namespace)
			assert.Equal(t, tc.annotations, cm.Annotations)
		})
	}
}

func TestPowerMonitorKubeRBACProxyConfig(t *testing.T) {
	tt := []struct {
		spec     v1alpha1.PowerMonitorInternalKeplerSpec
		name     string
		labels   k8s.StringMap
		scenario string
	}{
		{
			spec: v1alpha1.PowerMonitorInternalKeplerSpec{
				Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
					PowerMonitorKeplerDeploymentSpec: v1alpha1.PowerMonitorKeplerDeploymentSpec{
						Security: v1alpha1.PowerMonitorKeplerDeploymentSecuritySpec{
							Mode:           v1alpha1.SecurityModeRBAC,
							AllowedSANames: []string{"test-sa"},
						},
					},
					Namespace: "power-monitor-internal",
				},
			},
			name: SecretKubeRBACProxyConfigName,
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			scenario: "rbac case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: tc.spec,
				},
			}
			rbacConfig, err := createKubeRBACConfig([]string{"test-sa"})
			assert.NoError(t, err)
			configData := map[string]string{
				"config.yaml": rbacConfig,
			}
			secret, err := NewPowerMonitorKubeRBACProxyConfig(components.Full, &pmi)
			assert.NoError(t, err)
			assert.Equal(t, tc.name, secret.Name)
			assert.Equal(t, pmi.Spec.Kepler.Deployment.Namespace, secret.Namespace)
			assert.Equal(t, tc.labels.ToMap(), secret.Labels)
			assert.Equal(t, configData, secret.StringData)
			assert.Equal(t, corev1.SecretTypeOpaque, secret.Type)
		})
	}
}

func TestPowerMonitorUWMTokenSecret(t *testing.T) {
	tt := []struct {
		name      string
		namespace string
		labels    k8s.StringMap
		tokenData map[string]string
		scenario  string
	}{
		{
			name:      SecretUWMTokenName,
			namespace: "power-monitor-internal",
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor-internal",
				"app.kubernetes.io/part-of":                  "power-monitor-internal",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			tokenData: map[string]string{
				ServiceAccountTokenKey: "test-token",
			},
			scenario: "uwm and rbac case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
							Namespace: tc.namespace,
						},
					},
				},
			}
			secret := NewPowerMonitorUWMTokenSecret(components.Full, &pmi, "test-token")
			assert.Equal(t, tc.name, secret.Name)
			assert.Equal(t, tc.namespace, secret.Namespace)
			assert.Equal(t, tc.labels.ToMap(), secret.Labels)
			assert.Equal(t, tc.tokenData, secret.StringData)
			assert.Equal(t, corev1.SecretTypeOpaque, secret.Type)
		})
	}
}

func TestAnnotateWithSecretHash(t *testing.T) {
	tt := []struct {
		secret     *corev1.Secret
		annotation map[string]string
		scenario   string
	}{
		{
			secret: &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name: SecretTLSCertName,
				},
				Data: map[string][]byte{
					"tls.crt": []byte("cert-data"),
					"tls.key": []byte("key-data"),
				},
			},
			annotation: map[string]string{
				SecretTLSHashAnnotation + "-" + SecretTLSCertName: fmt.Sprintf("%x", xxhash.Sum64([]byte("tls.crtcert-datatls.keykey-data"))),
			},
			scenario: "tls secret case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor-internal",
				},
			}
			ds := NewPowerMonitorDaemonSet(components.Full, &pmi)
			AnnotateWithSecretHash(&ds.Spec.Template.ObjectMeta, tc.secret, SecretTLSHashAnnotation)
			actualAnnotation := k8s.AnnotationFromDS(ds)
			assert.Subset(t, actualAnnotation, tc.annotation)
		})
	}
}

func TestPowerMonitorServiceAccount(t *testing.T) {
	tt := []struct {
		name      string
		namespace string
		labels    k8s.StringMap
		scenario  string
	}{
		{
			name:      "power-monitor",
			namespace: "power-monitor",
			labels: k8s.StringMap{
				"app.kubernetes.io/component":                "exporter",
				"operator.sustainable-computing.io/internal": "power-monitor",
				"app.kubernetes.io/part-of":                  "power-monitor",
				"app.kubernetes.io/managed-by":               "kepler-operator",
			},
			scenario: "default case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: tc.name,
				},
				Spec: v1alpha1.PowerMonitorInternalSpec{
					Kepler: v1alpha1.PowerMonitorInternalKeplerSpec{
						Deployment: v1alpha1.PowerMonitorInternalKeplerDeploymentSpec{
							Namespace: tc.namespace,
						},
					},
				},
			}
			sa := NewPowerMonitorServiceAccount(&pmi)

			assert.Equal(t, tc.name, sa.Name)
			assert.Equal(t, tc.namespace, sa.Namespace)
			assert.Equal(t, tc.labels.ToMap(), sa.Labels)
			assert.Equal(t, "ServiceAccount", sa.Kind)
			assert.Equal(t, corev1.SchemeGroupVersion.String(), sa.APIVersion)
		})
	}
}

func TestMountConfigMapToDaemonSet(t *testing.T) {
	tt := []struct {
		configMap  *corev1.ConfigMap
		annotation map[string]string
		scenario   string
	}{
		{
			configMap: &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor",
				},
				Data: map[string]string{
					KeplerConfigFile: "test-config-content",
				},
			},
			annotation: map[string]string{
				ConfigMapHashAnnotation + "-power-monitor": fmt.Sprintf("%x", xxhash.Sum64([]byte("test-config-content"))),
			},
			scenario: "default case",
		},
		{
			configMap: &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name: "empty-config",
				},
				Data: map[string]string{
					KeplerConfigFile: "",
				},
			},
			annotation: map[string]string{
				ConfigMapHashAnnotation + "-empty-config": fmt.Sprintf("%x", xxhash.Sum64([]byte(""))),
			},
			scenario: "empty config case",
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			pmi := v1alpha1.PowerMonitorInternal{
				ObjectMeta: metav1.ObjectMeta{
					Name: "power-monitor",
				},
			}
			ds := NewPowerMonitorDaemonSet(components.Full, &pmi)
			MountConfigMapToDaemonSet(ds, tc.configMap)
			actualAnnotation := k8s.AnnotationFromDS(ds)
			assert.Subset(t, actualAnnotation, tc.annotation)
		})
	}
}

func TestAnnotateWithConfigMapHash(t *testing.T) {
	tt := []struct {
		cfm        *corev1.ConfigMap
		annotation map[string]string
		scenario   string
	}{
		{
			cfm: &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "test-cfm"},
				Data: map[string]string{
					"ca.crt": "certdata",
					"foo":    "bar",
				},
			},
			annotation: map[string]string{
				CABundleConfigMapAnnotation + "-" + "test-cfm": fmt.Sprintf("%x", xxhash.Sum64([]byte("ca.crtcertdatafoobar"))),
			},
			scenario: "ca bundle config case",
		},
	}
	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			sm := &monv1.ServiceMonitor{}
			err := AnnotateWithConfigMapHash(&sm.ObjectMeta, tc.cfm, CABundleConfigMapAnnotation, "")
			assert.NoError(t, err)
			assert.Equal(t, tc.annotation, sm.Annotations)
		})
	}
}

func TestAnnotateWithExpiration(t *testing.T) {
	tt := []struct {
		survival time.Duration
		scenario string
	}{
		{
			survival: 10 * time.Minute,
			scenario: "ten minute expiration time",
		},
		{
			survival: 1 * time.Hour,
			scenario: "one hour expiration time",
		},
	}
	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			secret := &corev1.Secret{}
			AnnotateWithExpiration(&secret.ObjectMeta, SecretTokenExpirationAnnotation, tc.survival)

			expirationStr, ok := secret.Annotations[SecretTokenExpirationAnnotation]
			assert.True(t, ok)
			expirationTime, err := time.Parse(time.RFC3339, expirationStr)
			assert.NoError(t, err)
			assert.WithinDuration(t, time.Now().Add(tc.survival), expirationTime, time.Second)
		})
	}
}

func TestGetExpirationFromAnnotation(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	expStr := now.Format(time.RFC3339)

	tt := []struct {
		meta         *metav1.ObjectMeta
		scenario     string
		expectNil    bool
		expectErr    bool
		expectedTime time.Time
	}{
		{
			meta: &metav1.ObjectMeta{
				Annotations: map[string]string{
					SecretTokenExpirationAnnotation: expStr,
				},
			},
			scenario:     "existing expiration annotation",
			expectNil:    false,
			expectErr:    false,
			expectedTime: now,
		},
		{
			meta:      &metav1.ObjectMeta{},
			scenario:  "nil annotations",
			expectNil: true,
			expectErr: false,
		},
		{
			meta: &metav1.ObjectMeta{
				Annotations: map[string]string{},
			},
			scenario:  "missing expiration annotation",
			expectNil: true,
			expectErr: false,
		},
		{
			meta: &metav1.ObjectMeta{
				Annotations: map[string]string{
					SecretTokenExpirationAnnotation: "not-a-time",
				},
			},
			scenario:  "invalid expiration annotation",
			expectNil: true,
			expectErr: true,
		},
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			expTime, err := GetExpirationFromAnnotation(tc.meta, SecretTokenExpirationAnnotation)
			if tc.expectErr {
				assert.Error(t, err)
				assert.Nil(t, expTime)
			} else {
				assert.NoError(t, err)
				if tc.expectNil {
					assert.Nil(t, expTime)
				} else {
					assert.NotNil(t, expTime)
					assert.Equal(t, tc.expectedTime, *expTime)
				}
			}
		})
	}
}
