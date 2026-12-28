package workloadinterface

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const allContainersAndProjectedVolumes = `{
  "apiVersion": "v1",
  "kind": "Pod",
  "metadata": {"name": "app"},
  "spec": {
    "initContainers": [
      {
        "name": "init",
        "envFrom": [{"secretRef": {"name": "init-secret"}}, {"configMapRef": {"name": "init-config"}}],
        "volumeMounts": [{"name": "secret-volume", "mountPath": "/secret"}]
      }
    ],
    "containers": [
      {
        "name": "main",
        "volumeMounts": [
          {"name": "projected-volume", "mountPath": "/projected"},
          {"name": "kube-api-access-x7k2p", "mountPath": "/var/run/secrets/kubernetes.io/serviceaccount"}
        ]
      },
      {"name": "no-refs"}
    ],
    "ephemeralContainers": [
      {"name": "debug", "env": [
        {"name": "A", "valueFrom": {"secretKeyRef": {"name": "debug-secret", "key": "a"}}},
        {"name": "B", "valueFrom": {"configMapKeyRef": {"name": "debug-config", "key": "b"}}}
      ]}
    ],
    "volumes": [
      {"name": "secret-volume", "secret": {"secretName": "volume-secret"}},
      {"name": "projected-volume", "projected": {"sources": [
        {"secret": {"name": "projected-secret1"}},
        {"configMap": {"name": "projected-config1"}},
        {"secret": {"name": "projected-secret2"}},
        {"configMap": {"name": "projected-config2"}},
        {"serviceAccountToken": {"path": "token"}}
      ]}},
      {"name": "kube-api-access-x7k2p", "projected": {"sources": [
        {"serviceAccountToken": {"path": "token"}},
        {"configMap": {"name": "kube-root-ca.crt"}},
        {"configMap": {"name": "openshift-service-ca.crt"}}
      ]}}
    ]
  }
}`

func TestSecretsAndConfigMapsOfAllContainersAndProjectedVolumes(t *testing.T) {
	workload, err := NewWorkload([]byte(allContainersAndProjectedVolumes))
	require.NoError(t, err)

	secretsOfContainer, err := workload.GetSecretsOfContainer()
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{
		"init":    {"volume-secret", "init-secret"},
		"main":    {"projected-secret1", "projected-secret2"},
		"no-refs": {},
		"debug":   {"debug-secret"},
	}, secretsOfContainer)

	configMapsOfContainer, err := workload.GetConfigMapsOfContainer()
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{
		"init":    {"init-config"},
		"main":    {"projected-config1", "projected-config2"},
		"no-refs": {},
		"debug":   {"debug-config"},
	}, configMapsOfContainer)

	secrets, err := workload.GetSecrets()
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"init-secret", "volume-secret", "projected-secret1", "projected-secret2", "debug-secret"}, secrets)

	configMaps, err := workload.GetConfigMaps()
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"init-config", "projected-config1", "projected-config2", "debug-config"}, configMaps)
}
