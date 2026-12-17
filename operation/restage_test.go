package operation_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/client"
	"github.com/cloudfoundry/go-cfclient/v3/config"
	"github.com/cloudfoundry/go-cfclient/v3/operation"
	"github.com/cloudfoundry/go-cfclient/v3/testutil"

	"github.com/stretchr/testify/require"
)

func setupHappyRestageRoutes(t *testing.T, g *testutil.ObjectJSONGenerator, app, pkg, build, dropletAssoc *testutil.JSONResource, buildGetOutputs []string, expectedDropletGUID string) {
	testutil.SetupMultiple([]testutil.MockRoute{
		{
			Method:   http.MethodGet,
			Endpoint: "/v3/packages",
			Output:   g.SinglePaged(pkg.JSON),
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
			Output:   buildGetOutputs,
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodPost,
			Endpoint: fmt.Sprintf("/v3/apps/%s/actions/stop", app.GUID),
			Output:   g.Single(app.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodPatch,
			Endpoint: fmt.Sprintf("/v3/apps/%s/relationships/current_droplet", app.GUID),
			Output:   g.Single(dropletAssoc.JSON),
			Status:   http.StatusOK,
			PostForm: fmt.Sprintf(`{"data": {"guid": "%s"}}`, expectedDropletGUID),
		},
		{
			Method:   http.MethodPost,
			Endpoint: fmt.Sprintf("/v3/apps/%s/actions/start", app.GUID),
			Output:   g.Single(app.JSON),
			Status:   http.StatusOK,
		},
	}, t)
}

// TestRestageApp verifies the happy path where the build is already STAGED on the first poll.
func TestRestageApp(t *testing.T) {
	serverURL := testutil.SetupFakeAPIServer()
	defer testutil.Teardown()

	g := testutil.NewObjectJSONGenerator()
	app := g.Application()
	pkg := g.Package("READY")
	droplet := g.Droplet()
	dropletAssoc := g.DropletAssociation()
	// build carries the droplet GUID so Builds.Get returns it after PollStaged
	build := g.BuildWithDroplet("STAGED", droplet.GUID)

	// Two GET build calls: one tick from PollStaged (STAGED → done), one manual Builds.Get
	setupHappyRestageRoutes(t, g, app, pkg, build, dropletAssoc,
		[]string{build.JSON, build.JSON}, droplet.GUID)

	c, _ := config.New(serverURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)

	restager := operation.NewAppRestageOperation(cf)
	result, err := restager.Restage(context.Background(), app.GUID)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, app.GUID, result.GUID)
}

// TestRestageApp_PollStagingToStaged verifies that polling advances from STAGING to STAGED
// and that the droplet GUID used for assignment comes from that build specifically.
func TestRestageApp_PollStagingToStaged(t *testing.T) {
	serverURL := testutil.SetupFakeAPIServer()
	defer testutil.Teardown()

	g := testutil.NewObjectJSONGenerator()
	app := g.Application()
	pkg := g.Package("READY")
	droplet := g.Droplet()
	dropletAssoc := g.DropletAssociation()

	// Two build snapshots with the same GUID: one STAGING (no droplet), one STAGED (with droplet)
	buildGUID := testutil.RandomGUID()
	stagingBuild := g.BuildWithGUID(buildGUID, "STAGING", "")
	stagedBuild := g.BuildWithGUID(buildGUID, "STAGED", droplet.GUID)

	// Three GET calls: STAGING (tick 1), STAGED (tick 2 → PollStaged returns), STAGED (manual Builds.Get)
	setupHappyRestageRoutes(t, g, app, pkg, stagingBuild, dropletAssoc,
		[]string{stagingBuild.JSON, stagedBuild.JSON, stagedBuild.JSON}, droplet.GUID)

	c, _ := config.New(serverURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)

	restager := operation.NewAppRestageOperation(cf)
	result, err := restager.Restage(context.Background(), app.GUID)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, app.GUID, result.GUID)
}

// TestRestageApp_FailedBuild verifies that a failed build returns an error and never stops the app.
func TestRestageApp_FailedBuild(t *testing.T) {
	serverURL := testutil.SetupFakeAPIServer()
	defer testutil.Teardown()

	g := testutil.NewObjectJSONGenerator()
	app := g.Application()
	pkg := g.Package("READY")
	failedBuild := g.Build("FAILED")

	testutil.SetupMultiple([]testutil.MockRoute{
		{
			Method:   http.MethodGet,
			Endpoint: "/v3/packages",
			Output:   g.SinglePaged(pkg.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodPost,
			Endpoint: "/v3/builds",
			Output:   g.Single(failedBuild.JSON),
			Status:   http.StatusCreated,
		},
		{
			Method:   http.MethodGet,
			Endpoint: fmt.Sprintf("/v3/builds/%s", failedBuild.GUID),
			Output:   []string{failedBuild.JSON},
			Status:   http.StatusOK,
		},
	}, t)

	c, _ := config.New(serverURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)

	restager := operation.NewAppRestageOperation(cf)
	_, err = restager.Restage(context.Background(), app.GUID)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "FAILED"), "expected FAILED in error, got: %s", err)
}

// TestRestageApp_MissingDroplet verifies that a STAGED build with no droplet GUID returns an
// error and never stops the app.
func TestRestageApp_MissingDroplet(t *testing.T) {
	serverURL := testutil.SetupFakeAPIServer()
	defer testutil.Teardown()

	g := testutil.NewObjectJSONGenerator()
	app := g.Application()
	pkg := g.Package("READY")
	// Build staged but droplet is null (template default)
	stagedBuild := g.Build("STAGED")

	testutil.SetupMultiple([]testutil.MockRoute{
		{
			Method:   http.MethodGet,
			Endpoint: "/v3/packages",
			Output:   g.SinglePaged(pkg.JSON),
			Status:   http.StatusOK,
		},
		{
			Method:   http.MethodPost,
			Endpoint: "/v3/builds",
			Output:   g.Single(stagedBuild.JSON),
			Status:   http.StatusCreated,
		},
		{
			Method:   http.MethodGet,
			Endpoint: fmt.Sprintf("/v3/builds/%s", stagedBuild.GUID),
			Output:   []string{stagedBuild.JSON, stagedBuild.JSON},
			Status:   http.StatusOK,
		},
	}, t)

	c, _ := config.New(serverURL, config.Token("", "fake-refresh-token"), config.SkipTLSValidation())
	cf, err := client.New(c)
	require.NoError(t, err)

	restager := operation.NewAppRestageOperation(cf)
	_, err = restager.Restage(context.Background(), app.GUID)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "no droplet GUID"), "expected 'no droplet GUID' in error, got: %s", err)
}
