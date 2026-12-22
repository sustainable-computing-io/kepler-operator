// SPDX-FileCopyrightText: 2025 The Kepler Authors
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admission/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

// The test goes through the handler of the webhook, because the handler decides whether there is a patch at all.
func TestPowerMonitorCustomDefaulterPatch(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, AddToScheme(scheme))
	handler := admission.WithDefaulter(scheme, &PowerMonitorCustomDefaulter{})

	tt := []struct {
		scenario string
		kepler   string
		patch    map[string]string
	}{
		{
			scenario: "missing config section is added",
			kepler:   `{"deployment":{"security":{"mode":"none"}}}`,
			patch:    map[string]string{"add /spec/kepler/config": `{"logLevel":"info"}`},
		},
		{
			scenario: "config section and empty tolerations stay untouched",
			kepler:   `{"config":{"logLevel":"debug"},"deployment":{"tolerations":[]}}`,
			patch:    map[string]string{"add /spec/kepler/deployment/security": `{"mode":"none"}`},
		},
		{
			scenario: "nothing to default",
			kepler:   `{"config":{"logLevel":"debug"},"deployment":{"security":{"mode":"none"},"tolerations":[]}}`,
			patch:    map[string]string{},
		},
	}

	for _, tc := range tt {
		t.Run(tc.scenario, func(t *testing.T) {
			raw := fmt.Sprintf(`{"apiVersion":%q,"kind":"PowerMonitor","metadata":{"name":%q},"spec":{"kepler":%s}}`,
				GroupVersion, PowerMonitorInstanceName, tc.kepler)
			response := handler.Handle(context.Background(), admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{
				Operation: admissionv1.Create,
				Object:    runtime.RawExtension{Raw: []byte(raw)},
			}})
			require.True(t, response.Allowed)

			patch := map[string]string{}
			for _, p := range response.Patches {
				// the patch also adds an empty status, which the API server ignores
				if strings.HasPrefix(p.Path, "/spec") {
					value, err := json.Marshal(p.Value)
					require.NoError(t, err)
					patch[p.Operation+" "+p.Path] = string(value)
				}
			}
			assert.Equal(t, tc.patch, patch)
		})
	}
}
