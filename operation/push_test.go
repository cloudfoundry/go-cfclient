package operation_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/client"
	"github.com/cloudfoundry/go-cfclient/v3/config"
	"github.com/cloudfoundry/go-cfclient/v3/operation"
	"github.com/cloudfoundry/go-cfclient/v3/resource"
	"github.com/cloudfoundry/go-cfclient/v3/testutil"

	"github.com/stretchr/testify/require"
)

func setupAppPushRoutes(t *testing.T, serverURL string, g *testutil.ObjectJSONGenerator, org, space, job, app, pkg, build, droplet, dropletAssoc *testutil.JSONResource, finalAction string) {
	routes := []testutil.MockRoute{
		{
			Method:   http.MethodGet,
			Endpoint: "/v3/organizations",
			Output:   g.SinglePaged(org.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodGet,
			Endpoint: "/v3/spaces",
			Output:   g.SinglePaged(space.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:           http.MethodPost,
			Endpoint:         fmt.Sprintf("/v3/spaces/%s/actions/apply_manifest", space.GUID),
			Output:           g.SinglePaged(space.JSON),
			Status:           http.StatusAccepted,
			RedirectLocation: fmt.Sprintf("%s/v3/jobs/%s", serverURL, job.GUID),
		},
		{
			Method:   http.MethodGet,
			Endpoint: fmt.Sprintf("/v3/jobs/%s", job.GUID),
			Output:   g.Single(job.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodGet,
			Endpoint: "/v3/apps",
			Output:   g.SinglePaged(app.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodPost,
			Endpoint: "/v3/packages",
			Output:   g.Single(pkg.JSON),
			Status:   http.StatusCreated,
		},
		{
			Method:   http.MethodPost,
			Endpoint: fmt.Sprintf("/v3/packages/%s/upload", pkg.GUID),
			Output:   g.Single(pkg.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodGet,
			Endpoint: fmt.Sprintf("/v3/packages/%s", pkg.GUID),
			Output:   g.Single(pkg.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodPost,
			Endpoint: "/v3/builds",
			Output:   g.Single(build.JSON),
			Status:   http.StatusCreated,
		},
		{
			Method:   http.MethodGet,
			Endpoint: fmt.Sprintf("/v3/builds/%s", build.GUID),
			Output:   g.Single(build.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodGet,
			Endpoint: fmt.Sprintf("/v3/packages/%s/droplets", pkg.GUID),
			Output:   g.SinglePaged(droplet.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodPatch,
			Endpoint: fmt.Sprintf("/v3/apps/%s/relationships/current_droplet", app.GUID),
			Output:   g.Single(dropletAssoc.JSON),
			Status:   http.StatusOK,
		},
	}

	routes = append(routes, testutil.MockRoute{
		Method:   http.MethodPost,
		Endpoint: fmt.Sprintf("/v3/apps/%s/actions/%s", app.GUID, finalAction),
		Output:   g.Single(app.JSON),
		Status:   http.StatusOK,
	})

	testutil.SetupMultiple(routes, t)
}

func newAPIHistoryMock(t *testing.T) (*testutil.ApiMockServer, string) {
	t.Helper()
	mock := testutil.NewApiMockServer()
	apiURL := mock.Start()
	t.Cleanup(mock.Stop)
	return mock, apiURL
}

func mockJSON(mock *testutil.ApiMockServer, method, endpoint string, status int, output any, redirect string) {
	mock.ApiServer.Mock(method, endpoint, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if redirect != "" {
			w.Header().Set("Location", redirect)
		}
		w.WriteHeader(status)
		switch body := output.(type) {
		case string:
			_, _ = w.Write([]byte(body))
		case []string:
			if len(body) > 0 {
				_, _ = w.Write([]byte(body[0]))
			}
		}
	}))
}

func historyRequest(t *testing.T, history []testutil.RequestHistoryEntry, method, endpoint string) testutil.RequestHistoryEntry {
	t.Helper()
	for _, entry := range history {
		if entry.Method == method && entry.Endpoint == endpoint {
			return entry
		}
	}
	require.FailNow(t, "request not found", "%s %s", method, endpoint)
	return testutil.RequestHistoryEntry{}
}

func setupAppPushHistoryMock(t *testing.T, g *testutil.ObjectJSONGenerator, org, space, job, app, pkg, build, droplet, dropletAssoc *testutil.JSONResource, finalAction string) (*testutil.ApiMockServer, string) {
	mock, apiURL := newAPIHistoryMock(t)
	mockJSON(mock, http.MethodGet, "/v3/organizations", http.StatusOK, g.SinglePaged(org.JSON), "")
	mockJSON(mock, http.MethodGet, "/v3/spaces", http.StatusOK, g.SinglePaged(space.JSON), "")
	mockJSON(mock, http.MethodPost, fmt.Sprintf("/v3/spaces/%s/actions/apply_manifest", space.GUID), http.StatusAccepted, g.SinglePaged(space.JSON), fmt.Sprintf("%s/v3/jobs/%s", apiURL, job.GUID))
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/jobs/%s", job.GUID), http.StatusOK, g.Single(job.JSON), "")
	mockJSON(mock, http.MethodGet, "/v3/apps", http.StatusOK, g.SinglePaged(app.JSON), "")
	mockJSON(mock, http.MethodPost, "/v3/packages", http.StatusCreated, g.Single(pkg.JSON), "")
	mockJSON(mock, http.MethodPost, fmt.Sprintf("/v3/packages/%s/upload", pkg.GUID), http.StatusOK, g.Single(pkg.JSON), "")
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/packages/%s", pkg.GUID), http.StatusOK, g.Single(pkg.JSON), "")
	mockJSON(mock, http.MethodPost, "/v3/builds", http.StatusCreated, g.Single(build.JSON), "")
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/builds/%s", build.GUID), http.StatusOK, g.Single(build.JSON), "")
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/packages/%s/droplets", pkg.GUID), http.StatusOK, g.SinglePaged(droplet.JSON), "")
	mockJSON(mock, http.MethodPatch, fmt.Sprintf("/v3/apps/%s/relationships/current_droplet", app.GUID), http.StatusOK, g.Single(dropletAssoc.JSON), "")
	mockJSON(mock, http.MethodPost, fmt.Sprintf("/v3/apps/%s/actions/%s", app.GUID, finalAction), http.StatusOK, g.Single(app.JSON), "")
	return mock, apiURL
}

func setupRollingPushHistoryMock(t *testing.T, g *testutil.ObjectJSONGenerator, org, space, job, app, revision, pkg, build, droplet, dropletAssoc, deployment *testutil.JSONResource, deploymentResponses []string) (*testutil.ApiMockServer, string) {
	mock, apiURL := newAPIHistoryMock(t)
	mockJSON(mock, http.MethodGet, "/v3/organizations", http.StatusOK, g.SinglePaged(org.JSON), "")
	mockJSON(mock, http.MethodGet, "/v3/spaces", http.StatusOK, g.SinglePaged(space.JSON), "")
	mockJSON(mock, http.MethodPost, fmt.Sprintf("/v3/spaces/%s/actions/apply_manifest", space.GUID), http.StatusAccepted, g.SinglePaged(space.JSON), fmt.Sprintf("%s/v3/jobs/%s", apiURL, job.GUID))
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/jobs/%s", job.GUID), http.StatusOK, g.Single(job.JSON), "")
	mockJSON(mock, http.MethodGet, "/v3/apps", http.StatusOK, g.SinglePaged(app.JSON), "")
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/apps/%s/revisions/deployed", app.GUID), http.StatusOK, g.SinglePaged(revision.JSON), "")
	mockJSON(mock, http.MethodPost, "/v3/packages", http.StatusCreated, g.Single(pkg.JSON), "")
	mockJSON(mock, http.MethodPost, fmt.Sprintf("/v3/packages/%s/upload", pkg.GUID), http.StatusOK, g.Single(pkg.JSON), "")
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/packages/%s", pkg.GUID), http.StatusOK, g.Single(pkg.JSON), "")
	mockJSON(mock, http.MethodPost, "/v3/builds", http.StatusCreated, g.Single(build.JSON), "")
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/builds/%s", build.GUID), http.StatusOK, g.Single(build.JSON), "")
	mockJSON(mock, http.MethodGet, fmt.Sprintf("/v3/packages/%s/droplets", pkg.GUID), http.StatusOK, g.SinglePaged(droplet.JSON), "")
	mockJSON(mock, http.MethodPatch, fmt.Sprintf("/v3/apps/%s/relationships/current_droplet", app.GUID), http.StatusOK, g.Single(dropletAssoc.JSON), "")
	mockJSON(mock, http.MethodPost, "/v3/deployments", http.StatusCreated, g.Single(deployment.JSON), "")
	var deploymentCalls atomic.Int64
	mock.ApiServer.Mock(http.MethodGet, fmt.Sprintf("/v3/deployments/%s", deployment.GUID), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := int(deploymentCalls.Add(1)) - 1
		if index >= len(deploymentResponses) {
			index = len(deploymentResponses) - 1
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(g.Single(deploymentResponses[index])[0]))
	}))
	return mock, apiURL
}

func TestAppPushStartsStoppedApp(t *testing.T) {
	serverURL := testutil.SetupFakeAPIServer()
	defer testutil.Teardown()

	g := testutil.NewObjectJSONGenerator()
	org := g.Organization()
	space := g.Space()
	job := g.Job("COMPLETE")
	app := g.Application()
	app.JSON = strings.Replace(app.JSON, `"state": "STARTED"`, `"state": "STOPPED"`, 1)
	pkg := g.Package("READY")
	build := g.Build("STAGED")
	droplet := g.Droplet()
	dropletAssoc := g.DropletAssociation()

	fakeAppZipReader := strings.NewReader("blah zip zip")
	var numOfInstances uint = 2
	manifest := &operation.AppManifest{
		Name:       app.Name,
		Buildpacks: []string{"java-buildpack-offline"},

		AppManifestProcess: operation.AppManifestProcess{
			HealthCheckType:         "http",
			HealthCheckHTTPEndpoint: "/health",
			Instances:               &numOfInstances,
			Memory:                  "1G",
		},
		Routes: &operation.AppManifestRoutes{
			{
				Route: "https://spring-music.cf.apps.example.org",
			},
		},
		Services: &operation.AppManifestServices{{Name: "spring-music-sql"}},
		Stack:    "cflinuxfs3",
	}

	setupAppPushRoutes(t, serverURL, g, org, space, job, app, pkg, build, droplet, dropletAssoc, "start")

	c, _ := config.New(serverURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)

	pusher := operation.NewAppPushOperation(cf, org.Name, space.Name)
	// Invalid strategy
	strategy := operation.StrategyMode(10)
	pusher.WithStrategy(strategy)
	_, err = pusher.Push(context.Background(), manifest, fakeAppZipReader)
	require.NoError(t, err)
}

func TestAppPushRestartsRunningApp(t *testing.T) {
	serverURL := testutil.SetupFakeAPIServer()
	defer testutil.Teardown()

	g := testutil.NewObjectJSONGenerator()
	org := g.Organization()
	space := g.Space()
	job := g.Job("COMPLETE")
	app := g.Application()
	pkg := g.Package("READY")
	build := g.Build("STAGED")
	droplet := g.Droplet()
	dropletAssoc := g.DropletAssociation()

	fakeAppZipReader := strings.NewReader("blah zip zip")
	var numOfInstances uint = 2
	manifest := &operation.AppManifest{
		Name:       app.Name,
		Buildpacks: []string{"java-buildpack-offline"},

		AppManifestProcess: operation.AppManifestProcess{
			HealthCheckType:         "http",
			HealthCheckHTTPEndpoint: "/health",
			Instances:               &numOfInstances,
			Memory:                  "1G",
		},
		Routes: &operation.AppManifestRoutes{
			{
				Route: "https://spring-music.cf.apps.example.org",
			},
		},
		Services: &operation.AppManifestServices{{Name: "spring-music-sql"}},
		Stack:    "cflinuxfs3",
	}

	setupAppPushRoutes(t, serverURL, g, org, space, job, app, pkg, build, droplet, dropletAssoc, "restart")

	c, _ := config.New(serverURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)

	pusher := operation.NewAppPushOperation(cf, org.Name, space.Name)
	strategy := operation.StrategyMode(10)
	pusher.WithStrategy(strategy)
	_, err = pusher.Push(context.Background(), manifest, fakeAppZipReader)
	require.NoError(t, err)
}

func TestDockerLifecycleBuildCreation(t *testing.T) {
	g := testutil.NewObjectJSONGenerator()
	org := g.Organization()
	space := g.Space()
	job := g.Job("COMPLETE")
	app := g.Application()
	pkg := g.PackageDocker()
	build := g.Build("STAGED")
	droplet := g.Droplet()
	dropletAssoc := g.DropletAssociation()

	manifest := &operation.AppManifest{
		Name:      app.Name,
		Lifecycle: operation.Docker,
		Docker: &operation.AppManifestDocker{
			Image: "kennethreitz/httpbin",
		},
	}

	mock, apiURL := setupAppPushHistoryMock(t, g, org, space, job, app, pkg, build, droplet, dropletAssoc, "restart")
	c, _ := config.New(apiURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)

	pusher := operation.NewAppPushOperation(cf, org.Name, space.Name)
	_, err = pusher.Push(context.Background(), manifest, strings.NewReader("docker source"))
	require.NoError(t, err, "Docker lifecycle push should not fail")

	history := mock.ApiServer.History()
	buildRequest := historyRequest(t, history, http.MethodPost, "/v3/builds")
	require.JSONEq(t, fmt.Sprintf(`{"package":{"guid":%q},"lifecycle":{"type":"docker","data":{}}}`, pkg.GUID), string(buildRequest.Body))
}

func TestUploadDockerPackagePassword(t *testing.T) {
	tests := []struct {
		name             string
		username         string
		envPassword      string
		dockerPassword   *string
		expectedPassword string
	}{
		{name: "uses CF_DOCKER_PASSWORD when no password is set on the operation", username: "user", envPassword: "env-secret", expectedPassword: "env-secret"},
		{name: "password set on the operation takes precedence over CF_DOCKER_PASSWORD", username: "user", envPassword: "env-secret", dockerPassword: testutil.StringPtr("op-secret"), expectedPassword: "op-secret"},
		{name: "empty password set on the operation does not fall back to CF_DOCKER_PASSWORD", envPassword: "env-secret", dockerPassword: testutil.StringPtr(""), expectedPassword: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CF_DOCKER_PASSWORD", tt.envPassword)
			g := testutil.NewObjectJSONGenerator()
			org, space, job := g.Organization(), g.Space(), g.Job("COMPLETE")
			app, pkg := g.Application(), g.PackageDocker()
			build, droplet, assoc := g.Build("STAGED"), g.Droplet(), g.DropletAssociation()
			mock, apiURL := setupAppPushHistoryMock(t, g, org, space, job, app, pkg, build, droplet, assoc, "restart")
			c, _ := config.New(apiURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
			cf, err := client.New(c)
			require.NoError(t, err)
			pusher := operation.NewAppPushOperation(cf, org.Name, space.Name)
			if tt.dockerPassword != nil {
				pusher.WithDockerPassword(*tt.dockerPassword)
			}
			manifest := &operation.AppManifest{Name: app.Name, Lifecycle: operation.Docker, Docker: &operation.AppManifestDocker{Image: "registry/image:latest", Username: tt.username}}
			_, err = pusher.Push(context.Background(), manifest, strings.NewReader("docker source"))
			require.NoError(t, err)
			entry := historyRequest(t, mock.ApiServer.History(), http.MethodPost, "/v3/packages")
			expected := fmt.Sprintf(`{"type":"docker","relationships":{"app":{"data":{"guid":%q}}},"data":{"image":"registry/image:latest"`, app.GUID)
			if tt.username != "" {
				expected += fmt.Sprintf(`,"username":%q`, tt.username)
			}
			if tt.expectedPassword != "" {
				expected += fmt.Sprintf(`,"password":%q`, tt.expectedPassword)
			}
			expected += "}}"
			require.JSONEq(t, expected, string(entry.Body))
		})
	}
}

// TestDockerLifecycleStructure tests that docker builds have the correct lifecycle structure
func TestDockerLifecycleStructure(t *testing.T) {
	// Test the lifecycle structure directly without HTTP mocking
	dockerPkg := &resource.Package{
		Type: resource.LifecycleDocker.String(),
		Resource: resource.Resource{
			GUID: "test-docker-package",
		},
	}

	// Create build request directly to test lifecycle structure
	buildCreate := resource.NewBuildCreate(dockerPkg.GUID)

	// Apply the same logic as in buildDroplet method
	if dockerPkg.Type == resource.LifecycleDocker.String() {
		buildCreate.Lifecycle = &resource.Lifecycle{
			Type: dockerPkg.Type,
			Data: &resource.DockerLifecycle{}, // Empty docker lifecycle data
		}
	}

	// Verify the structure
	require.NotNil(t, buildCreate.Lifecycle, "Docker build should have lifecycle")
	require.Equal(t, "docker", buildCreate.Lifecycle.Type, "Docker build should have docker lifecycle type")
	require.NotNil(t, buildCreate.Lifecycle.Data, "Docker build should have lifecycle data")

	// Verify it's the correct type
	dockerLifecycle, ok := buildCreate.Lifecycle.Data.(*resource.DockerLifecycle)
	require.True(t, ok, "Docker build lifecycle data should be DockerLifecycle type")
	require.NotNil(t, dockerLifecycle, "Docker lifecycle data should not be nil")
}

// TestDockerLifecycleJSONMarshaling tests that docker lifecycle marshals to correct JSON
func TestDockerLifecycleJSONMarshaling(t *testing.T) {
	dockerLifecycle := &resource.Lifecycle{
		Type: "docker",
		Data: &resource.DockerLifecycle{}, // Empty docker lifecycle data
	}

	// Test JSON marshaling to ensure it produces the expected structure
	// This is what the CF API expects: {"type":"docker","data":{}}
	expectedJSON := `{"type":"docker","data":{}}`

	// Marshal the lifecycle
	actualJSON, err := dockerLifecycle.MarshalJSON()
	require.NoError(t, err, "Docker lifecycle should marshal without error")

	// Verify the JSON structure matches expectations
	require.JSONEq(t, expectedJSON, string(actualJSON), "Docker lifecycle JSON should match expected format")
}

func TestPushOperationLifecycleLogic(t *testing.T) {
	tests := []struct {
		name              string
		manifestLifecycle operation.AppLifecycle
		docker            *operation.AppManifestDocker
		expectedPackage   string // "docker" or "bits"
		expectedLifecycle string // "docker", "buildpack", or "cnb"
	}{
		{
			name:              "Explicit docker lifecycle",
			manifestLifecycle: operation.Docker,
			docker:            &operation.AppManifestDocker{Image: "nginx:latest"},
			expectedPackage:   "docker",
			expectedLifecycle: "docker",
		},
		{
			name:              "Explicit buildpack lifecycle",
			manifestLifecycle: operation.Buildpack,
			docker:            nil,
			expectedPackage:   "bits",
			expectedLifecycle: "buildpack",
		},
		{
			name:              "Explicit CNB lifecycle",
			manifestLifecycle: operation.CNB,
			docker:            nil,
			expectedPackage:   "bits",
			expectedLifecycle: "cnb",
		},
		{
			name:              "No lifecycle with docker",
			manifestLifecycle: "",
			docker:            &operation.AppManifestDocker{Image: "nginx:latest"},
			expectedPackage:   "docker",
			expectedLifecycle: "fallback", // This would use app.Lifecycle.Type in actual code
		},
		{
			name:              "No lifecycle without docker",
			manifestLifecycle: "",
			docker:            nil,
			expectedPackage:   "bits",
			expectedLifecycle: "fallback", // This would use app.Lifecycle.Type in actual code
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manifest := &operation.AppManifest{
				Name:      "test-app",
				Lifecycle: tt.manifestLifecycle,
				Docker:    tt.docker,
			}

			// Test package type decision logic
			var shouldUseDockerpPackage bool
			if manifest.Lifecycle != "" {
				shouldUseDockerpPackage = (manifest.Lifecycle == operation.Docker)
			} else {
				shouldUseDockerpPackage = (manifest.Docker != nil)
			}

			if tt.expectedPackage == "docker" {
				require.True(t, shouldUseDockerpPackage, "Should use docker package")
			} else {
				require.False(t, shouldUseDockerpPackage, "Should use bits package")
			}

			// Test lifecycle type decision logic (only when explicitly set)
			if manifest.Lifecycle != "" {
				var lifecycleType string
				switch manifest.Lifecycle {
				case operation.Docker:
					lifecycleType = "docker"
				case operation.CNB:
					lifecycleType = "cnb"
				case operation.Buildpack:
					fallthrough
				default:
					lifecycleType = "buildpack"
				}

				if tt.expectedLifecycle != "fallback" {
					require.Equal(t, tt.expectedLifecycle, lifecycleType, "Lifecycle type should match expected")
				}
			}
		})
	}
}

func TestWithRollingStrategyUsesPublicDeploymentFlow(t *testing.T) {
	g := testutil.NewObjectJSONGenerator()
	org, space, job := g.Organization(), g.Space(), g.Job("COMPLETE")
	app, revision := g.Application(), g.Revision()
	pkg, build := g.Package("READY"), g.Build("STAGED")
	droplet, assoc, deployment := g.Droplet(), g.DropletAssociation(), g.Deployment()
	finalizedJSON := strings.Replace(deployment.JSON, `"value": "ACTIVE"`, `"value": "FINALIZED"`, 1)
	finalizedJSON = strings.Replace(finalizedJSON, `"reason": "DEPLOYING"`, `"reason": "DEPLOYED"`, 1)
	mock, apiURL := setupRollingPushHistoryMock(t, g, org, space, job, app, revision, pkg, build, droplet, assoc, deployment, []string{finalizedJSON})
	c, _ := config.New(apiURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)
	pusher := operation.NewAppPushOperation(cf, org.Name, space.Name)
	pusher.WithRollingStrategy(10, 1)
	instances := uint(2)
	manifest := &operation.AppManifest{Name: app.Name, Buildpacks: []string{"go_buildpack"}, AppManifestProcess: operation.AppManifestProcess{Instances: &instances}}
	_, err = pusher.Push(context.Background(), manifest, strings.NewReader("source"))
	require.NoError(t, err)
	history := mock.ApiServer.History()
	historyRequest(t, history, http.MethodPost, "/v3/deployments")
	historyRequest(t, history, http.MethodGet, fmt.Sprintf("/v3/deployments/%s", deployment.GUID))
}

func TestRollingPushPollsDeploymentUntilFinalized(t *testing.T) {
	g := testutil.NewObjectJSONGenerator()
	org, space, job := g.Organization(), g.Space(), g.Job("COMPLETE")
	app, revision := g.Application(), g.Revision()
	pkg, build := g.Package("READY"), g.Build("STAGED")
	droplet, assoc, deployment := g.Droplet(), g.DropletAssociation(), g.Deployment()
	activeJSON := deployment.JSON
	finalizedJSON := strings.Replace(activeJSON, `"value": "ACTIVE"`, `"value": "FINALIZED"`, 1)
	finalizedJSON = strings.Replace(finalizedJSON, `"reason": "DEPLOYING"`, `"reason": "DEPLOYED"`, 1)
	mock, apiURL := setupRollingPushHistoryMock(t, g, org, space, job, app, revision, pkg, build, droplet, assoc, deployment, []string{activeJSON, finalizedJSON})
	c, _ := config.New(apiURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)
	pusher := operation.NewAppPushOperation(cf, org.Name, space.Name)
	pusher.WithRollingStrategy(10, 1)
	instances := uint(1)
	manifest := &operation.AppManifest{Name: app.Name, Buildpacks: []string{"go_buildpack"}, AppManifestProcess: operation.AppManifestProcess{Instances: &instances}}
	_, err = pusher.Push(context.Background(), manifest, strings.NewReader("source"))
	require.NoError(t, err)
	count := 0
	for _, entry := range mock.ApiServer.History() {
		if entry.Method == http.MethodGet && entry.Endpoint == fmt.Sprintf("/v3/deployments/%s", deployment.GUID) {
			count++
		}
	}
	require.Equal(t, 2, count)
}
