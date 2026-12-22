package operation_test

import (
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/operation"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v2"
	yamlv3 "go.yaml.in/yaml/v3"
)

const fullSpringMusicYaml = `applications:
- name: spring-music
  buildpacks:
  - java_buildpack_offline
  env:
    SPRING_CLOUD_PROFILE: dev
  routes:
  - route: spring-music-egregious-porcupine-oa.apps.example.org
  services:
  - name: my-sql
  stack: cflinuxfs3
  command: java
  disk_quota: 1G
  health-check-type: http
  health-check-http-endpoint: /health
  instances: 2
  log-rate-limit-per-second: 100MB
  memory: 1G
  timeout: 60
`

const minimalSpringMusicYaml = `applications:
- name: spring-music
  buildpacks:
  - java_buildpack_offline
  no-route: true
  stack: cflinuxfs3
  health-check-type: port
  health-check-http-endpoint: /
  instances: 1
  memory: 1G
`

const fullSpringMusicYamlV2 = `applications:
  - name: spring-music
    buildpacks:
      - java_buildpack_offline
    env:
      SPRING_CLOUD_PROFILE: dev
    routes:
      - route: spring-music-egregious-porcupine-oa.apps.example.org
    services:
      - name: my-sql
        binding_name: mysql
        parameters:
          name: mysql
      - oauth2
    stack: cflinuxfs3
    command: java
    disk_quota: 1G
    health-check-type: http
    health-check-http-endpoint: /health
    instances: 2
    log-rate-limit-per-second: 100MB
    memory: 1G
    timeout: 60
`

func TestManifestMarshalling(t *testing.T) {
	var numOfInstances uint = 2
	m := &operation.Manifest{
		Applications: []*operation.AppManifest{
			{
				Name:       "spring-music",
				Buildpacks: []string{"java_buildpack_offline"},
				Env: map[string]string{
					"SPRING_CLOUD_PROFILE": "dev",
				},
				NoRoute: false,
				Routes: &operation.AppManifestRoutes{
					{Route: "spring-music-egregious-porcupine-oa.apps.example.org"},
				},
				Services: &operation.AppManifestServices{
					{Name: "my-sql"},
				},
				Stack: "cflinuxfs3",
				AppManifestProcess: operation.AppManifestProcess{
					HealthCheckType:         "http",
					HealthCheckHTTPEndpoint: "/health",
					Instances:               &numOfInstances,
					LogRateLimitPerSecond:   "100MB",
					Memory:                  "1G",
					Timeout:                 60,
					Command:                 "java",
					DiskQuota:               "1G",
				},
			},
		},
	}
	b, err := yaml.Marshal(&m)
	require.NoError(t, err)
	require.Equal(t, fullSpringMusicYaml, string(b))

	a := operation.NewAppManifest("spring-music")
	a.Buildpacks = []string{"java_buildpack_offline"}
	a.Memory = "1G"
	a.NoRoute = true
	a.Stack = "cflinuxfs3"

	m = &operation.Manifest{
		Applications: []*operation.AppManifest{a},
	}
	b, err = yaml.Marshal(&m)
	require.NoError(t, err)
	require.Equal(t, minimalSpringMusicYaml, string(b))
}

func TestManifestUnMarshalling(t *testing.T) {
	var m operation.Manifest

	err := yaml.Unmarshal([]byte(fullSpringMusicYamlV2), &m)
	require.NoError(t, err)
	require.Equal(t, "my-sql", (*m.Applications[0].Services)[0].Name)
	require.Equal(t, "mysql", (*m.Applications[0].Services)[0].BindingName)
	require.Equal(t, "mysql", (*m.Applications[0].Services)[0].Parameters["name"])
	require.Equal(t, "oauth2", (*m.Applications[0].Services)[1].Name)
	require.Equal(t, "spring-music", m.Applications[0].Name)
	require.Equal(t, "dev", m.Applications[0].Env["SPRING_CLOUD_PROFILE"])
	require.Equal(t, 1, len(m.Applications))
	require.Equal(t, 2, len(*m.Applications[0].Services))

	err = yamlv3.Unmarshal([]byte(fullSpringMusicYamlV2), &m)
	require.NoError(t, err)
	require.Equal(t, "my-sql", (*m.Applications[0].Services)[0].Name)
	require.Equal(t, "mysql", (*m.Applications[0].Services)[0].BindingName)
	require.Equal(t, "mysql", (*m.Applications[0].Services)[0].Parameters["name"])
	require.Equal(t, "oauth2", (*m.Applications[0].Services)[1].Name)
	require.Equal(t, "spring-music", m.Applications[0].Name)
	require.Equal(t, "dev", m.Applications[0].Env["SPRING_CLOUD_PROFILE"])
	require.Equal(t, 1, len(m.Applications))
	require.Equal(t, 2, len(*m.Applications[0].Services))
}

func TestManifestLifecycle(t *testing.T) {
	t.Run("Marshall with buildpack lifecycle", func(t *testing.T) {
		m := &operation.Manifest{
			Applications: []*operation.AppManifest{
				{
					Name:      "test-app",
					Lifecycle: operation.Buildpack,
				},
			},
		}
		b, err := yaml.Marshal(&m)
		require.NoError(t, err)
		require.Contains(t, string(b), "lifecycle: buildpack")
	})

	t.Run("Marshall with docker lifecycle", func(t *testing.T) {
		m := &operation.Manifest{
			Applications: []*operation.AppManifest{
				{
					Name:      "test-app",
					Lifecycle: operation.Docker,
				},
			},
		}
		b, err := yaml.Marshal(&m)
		require.NoError(t, err)
		require.Contains(t, string(b), "lifecycle: docker")
	})

	t.Run("Marshall with cnb lifecycle", func(t *testing.T) {
		m := &operation.Manifest{
			Applications: []*operation.AppManifest{
				{
					Name:      "test-app",
					Lifecycle: operation.CNB,
				},
			},
		}
		b, err := yaml.Marshal(&m)
		require.NoError(t, err)
		require.Contains(t, string(b), "lifecycle: cnb")
	})

	t.Run("Marshall without lifecycle (omitempty)", func(t *testing.T) {
		m := &operation.Manifest{
			Applications: []*operation.AppManifest{
				{
					Name: "test-app",
				},
			},
		}
		b, err := yaml.Marshal(&m)
		require.NoError(t, err)
		require.NotContains(t, string(b), "lifecycle:")
	})

	t.Run("Unmarshall with buildpack lifecycle", func(t *testing.T) {
		yamlData := `applications:
- name: test-app
  lifecycle: buildpack`

		var m operation.Manifest
		err := yaml.Unmarshal([]byte(yamlData), &m)
		require.NoError(t, err)
		require.Equal(t, operation.Buildpack, m.Applications[0].Lifecycle)
	})

	t.Run("Unmarshall with docker lifecycle", func(t *testing.T) {
		yamlData := `applications:
- name: test-app
  lifecycle: docker`

		var m operation.Manifest
		err := yaml.Unmarshal([]byte(yamlData), &m)
		require.NoError(t, err)
		require.Equal(t, operation.Docker, m.Applications[0].Lifecycle)
	})

	t.Run("Unmarshall with cnb lifecycle", func(t *testing.T) {
		yamlData := `applications:
- name: test-app
  lifecycle: cnb`

		var m operation.Manifest
		err := yaml.Unmarshal([]byte(yamlData), &m)
		require.NoError(t, err)
		require.Equal(t, operation.CNB, m.Applications[0].Lifecycle)
	})

	t.Run("Unmarshall without lifecycle (empty)", func(t *testing.T) {
		yamlData := `applications:
- name: test-app`

		var m operation.Manifest
		err := yaml.Unmarshal([]byte(yamlData), &m)
		require.NoError(t, err)
		require.Equal(t, operation.AppLifecycle(""), m.Applications[0].Lifecycle)
	})
}
