package cloudsupport

import (
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/moby/moby/api/types/registry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
)

func TestParseSecret(t *testing.T) {
	enc := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

	tests := []struct {
		name    string
		secret  *corev1.Secret
		want    []registry.AuthConfig
		wantErr bool
	}{
		{
			name: "dockerconfigjson",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockerConfigJson,
				Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{"registry.example.com":{"username":"user","password":"pass"}}}`)},
			},
			want: []registry.AuthConfig{
				{Username: "user", Password: "pass", Auth: enc("user:pass"), ServerAddress: "registry.example.com"},
			},
		},
		{
			name: "dockercfg with username and password",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigKey: []byte(`{"image-registry.openshift-image-registry.svc:5000":{"username":"serviceaccount","password":"token","email":"serviceaccount@example.org","auth":"` + enc("serviceaccount:token") + `"}}`)},
			},
			want: []registry.AuthConfig{
				{Username: "serviceaccount", Password: "token", Auth: enc("serviceaccount:token"), ServerAddress: "image-registry.openshift-image-registry.svc:5000"},
			},
		},
		{
			name: "dockercfg with only auth",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigKey: []byte(`{"https://index.docker.io/v1/":{"auth":"` + enc("user:pass") + `","email":"user@example.com"}}`)},
			},
			want: []registry.AuthConfig{
				{Username: "user", Password: "pass", Auth: enc("user:pass"), ServerAddress: "https://index.docker.io/v1/"},
			},
		},
		{
			name: "dockercfg with colons in auth-only password",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigKey: []byte(`{"registry.example.com":{"auth":"` + enc("reader:part:two") + `"}}`)},
			},
			want: []registry.AuthConfig{
				{Username: "reader", Password: "part:two", Auth: enc("reader:part:two"), ServerAddress: "registry.example.com"},
			},
		},
		{
			name: "dockercfg with several registries",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigKey: []byte(`{"a.example.com":{"username":"a","password":"1"},"b.example.com":{"username":"b","password":"2"}}`)},
			},
			want: []registry.AuthConfig{
				{Username: "a", Password: "1", Auth: enc("a:1"), ServerAddress: "a.example.com"},
				{Username: "b", Password: "2", Auth: enc("b:2"), ServerAddress: "b.example.com"},
			},
		},
		{
			name: "dockercfg scoped by the registry key",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigKey: []byte(`{"registry.example.com":{"username":"user","password":"pass","serveraddress":"other.example.com"}}`)},
			},
			want: []registry.AuthConfig{
				{Username: "user", Password: "pass", Auth: enc("user:pass"), ServerAddress: "registry.example.com"},
			},
		},
		{
			name: "dockercfg without a registry key",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigKey: []byte(`{"":{"username":"a","password":"1","serveraddress":"other.example.com"}," ":{"username":"b","password":"2"},"registry.example.com":{"username":"c","password":"3"}}`)},
			},
			want: []registry.AuthConfig{
				{Username: "c", Password: "3", Auth: enc("c:3"), ServerAddress: "registry.example.com"},
			},
		},
		{
			name: "dockercfg without registries",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigKey: []byte(`{}`)},
			},
			want: nil,
		},
		{
			name: "dockercfg that is not valid JSON",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigKey: []byte(`not json`)},
			},
			wantErr: true,
		},
		{
			name: "dockercfg without the .dockercfg key",
			secret: &corev1.Secret{
				Type: corev1.SecretTypeDockercfg,
				Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{}}`)},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSecret(tt.secret)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestGetSecretContent_Dockercfg(t *testing.T) {
	secret := &corev1.Secret{
		Type: corev1.SecretTypeDockercfg,
		Data: map[string][]byte{corev1.DockerConfigKey: []byte(`{"registry.example.com":{"username":"user","password":"pass","email":"user@example.com"}}`)},
	}

	content, err := GetSecretContent(secret)
	assert.NoError(t, err)
	assert.Equal(t, DockerConfig{"registry.example.com": {Username: "user", Password: "pass"}}, content)
}

func TestParseDockerConfigJSONAuth(t *testing.T) {
	for _, password := range []string{"password", "part:two", ":leading:and:trailing:"} {
		t.Run(password, func(t *testing.T) {
			auth := base64.StdEncoding.EncodeToString([]byte("reader:" + password))
			secret := &corev1.Secret{
				Type: corev1.SecretTypeDockerConfigJson,
				Data: map[string][]byte{
					corev1.DockerConfigJsonKey: []byte(fmt.Sprintf(`{"auths":{"registry.example":{"auth":%q}}}`, auth)),
				},
			}
			configs, err := ParseSecret(secret)
			require.NoError(t, err)
			require.Len(t, configs, 1)
			require.Equal(t, "reader", configs[0].Username)
			require.Equal(t, password, configs[0].Password)
			require.Equal(t, auth, configs[0].Auth)
			require.Equal(t, "registry.example", configs[0].ServerAddress)
		})
	}
}
