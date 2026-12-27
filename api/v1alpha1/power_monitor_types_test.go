// SPDX-FileCopyrightText: 2025 The Kepler Authors
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// configPattern returns the validation pattern of a spec.kepler.config field in a generated CRD.
func configPattern(t *testing.T, crd, field string) *regexp.Regexp {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "crd", "bases", "kepler.system.sustainable.computing.io_"+crd+".yaml"))
	require.NoError(t, err)

	type schema struct {
		Pattern    string            `yaml:"pattern"`
		Properties map[string]schema `yaml:"properties"`
	}
	var parsed struct {
		Spec struct {
			Versions []struct {
				Schema struct {
					OpenAPIV3Schema schema `yaml:"openAPIV3Schema"`
				} `yaml:"schema"`
			} `yaml:"versions"`
		} `yaml:"spec"`
	}
	require.NoError(t, yaml.Unmarshal(data, &parsed))
	require.NotEmpty(t, parsed.Spec.Versions)

	config := parsed.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"].Properties["kepler"].Properties["config"]
	pattern := config.Properties[field].Pattern
	require.NotEmpty(t, pattern)
	return regexp.MustCompile(pattern)
}

func TestDurationPattern(t *testing.T) {
	for _, crd := range []string{"powermonitors", "powermonitorinternals"} {
		for _, field := range []string{"staleness", "sampleRate"} {
			pattern := configPattern(t, crd, field)

			for _, value := range []string{"0s", "500ms", "1.5s", "5s", "60s", "1m", "90s", "1h", "1h30m", "500us", "100ns"} {
				t.Run(crd+"/"+field+"/"+value, func(t *testing.T) {
					assert.Regexp(t, pattern, value)

					// the operator writes the value back in Go's format, e.g. 1m as 1m0s
					d, err := time.ParseDuration(value)
					require.NoError(t, err)
					assert.Regexp(t, pattern, d.String())
				})
			}

			for _, value := range []string{"", "-5s", "5", "s", "1m-5s", "1m 5s", "1d"} {
				t.Run(crd+"/"+field+"/invalid "+value, func(t *testing.T) {
					assert.NotRegexp(t, pattern, value)
				})
			}
		}
	}
}
