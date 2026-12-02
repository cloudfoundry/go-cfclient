package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/client"
	"github.com/cloudfoundry/go-cfclient/v3/resource"
	"github.com/cloudfoundry/go-cfclient/v3/testutil"
)

func TestBuilds(t *testing.T) {
	g := testutil.NewObjectJSONGenerator()
	build := g.Build("STAGED").JSON
	build2 := g.Build("STAGED").JSON
	build3 := g.Build("STAGED").JSON
	build4 := g.Build("STAGED").JSON

	tests := []client.RouteTest{
		{
			Description: "Create build",
			Route: testutil.MockRoute{
				Method:   "POST",
				Endpoint: "/v3/builds",
				Output:   g.Single(build),
				Status:   http.StatusCreated,
				PostForm: `{"metadata":{"labels":{"foo":"bar"},"annotations":null},"package":{"guid":"993386e8-5f68-403c-b372-d4aba7c71dbc"}}`},
			Expected: build,
			Action: func(c *client.Client, t *testing.T) (any, error) {
				r := resource.NewBuildCreate("993386e8-5f68-403c-b372-d4aba7c71dbc")
				r.Metadata = resource.NewMetadata().WithLabel("", "foo", "bar")
				return c.Builds.Create(context.Background(), r)
			},
		},
		{
			Description: "Get build",
			Route: testutil.MockRoute{
				Method:   "GET",
				Endpoint: "/v3/builds/be9db090-ad79-41c1-9a01-6200d896f20f",
				Output:   g.Single(build),
				Status:   http.StatusOK,
			},
			Expected: build,
			Action: func(c *client.Client, t *testing.T) (any, error) {
				return c.Builds.Get(context.Background(), "be9db090-ad79-41c1-9a01-6200d896f20f")
			},
		},
		{
			Description: "Delete build",
			Route: testutil.MockRoute{
				Method:   "DELETE",
				Endpoint: "/v3/builds/be9db090-ad79-41c1-9a01-6200d896f20f",
				Status:   http.StatusAccepted,
			},
			Action: func(c *client.Client, t *testing.T) (any, error) {
				return nil, c.Builds.Delete(context.Background(), "be9db090-ad79-41c1-9a01-6200d896f20f")
			},
		},
		{
			Description: "Update build metadata",
			Route: testutil.MockRoute{
				Method:   "PATCH",
				Endpoint: "/v3/builds/be9db090-ad79-41c1-9a01-6200d896f20f",
				Output:   g.Single(build),
				PostForm: `{"metadata":{"labels":{"env":"dev"},"annotations":{"foo": "bar"}}}`,
				Status:   http.StatusOK,
			},
			Expected: build,
			Action: func(c *client.Client, t *testing.T) (any, error) {
				r := resource.NewBuildUpdate()
				r.Metadata = resource.NewMetadata().
					WithAnnotation("", "foo", "bar").
					WithLabel("", "env", "dev")
				return c.Builds.Update(context.Background(), "be9db090-ad79-41c1-9a01-6200d896f20f", r)
			},
		},
		{
			Description: "Update build image",
			Route: testutil.MockRoute{
				Method:   "PATCH",
				Endpoint: "/v3/builds/be9db090-ad79-41c1-9a01-6200d896f20f",
				Output:   g.Single(build),
				PostForm: `{"state": "STAGED", "lifecycle": {"type": "docker", "data": {"image": "image-identifier"}}}`,
				Status:   http.StatusOK,
			},
			Expected: build,
			Action: func(c *client.Client, t *testing.T) (any, error) {
				r := resource.NewBuildUpdate()
				r.State = "STAGED"
				r.Lifecycle = &resource.Lifecycle{
					Type: "docker",
					Data: &resource.DockerLifecycle{
						Image: "image-identifier",
					},
				}
				return c.Builds.Update(context.Background(), "be9db090-ad79-41c1-9a01-6200d896f20f", r)
			},
		},
		{
			Description: "List first page of builds",
			Route: testutil.MockRoute{
				Method:   "GET",
				Endpoint: "/v3/builds",
				Output:   g.SinglePaged(build),
				Status:   http.StatusOK,
			},
			Expected: g.Array(build),
			Action: func(c *client.Client, t *testing.T) (any, error) {
				builds, _, err := c.Builds.List(context.Background(), client.NewBuildListOptions())
				return builds, err
			},
		},
		{
			Description: "List all builds",
			Route: testutil.MockRoute{
				Method:   "GET",
				Endpoint: "/v3/builds",
				Output:   g.Paged([]string{build, build2}, []string{build3, build4}),
				Status:   http.StatusOK},
			Expected: g.Array(build, build2, build3, build4),
			Action: func(c *client.Client, t *testing.T) (any, error) {
				return c.Builds.ListAll(context.Background(), nil)
			},
		},
		{
			Description: "List first page of builds for app",
			Route: testutil.MockRoute{
				Method:   "GET",
				Endpoint: "/v3/apps/1cb006ee-fb05-47e1-b541-c34179ddc446/builds",
				Output:   g.SinglePaged(build),
				Status:   http.StatusOK,
			},
			Expected: g.Array(build),
			Action: func(c *client.Client, t *testing.T) (any, error) {
				builds, _, err := c.Builds.ListForApp(context.Background(), "1cb006ee-fb05-47e1-b541-c34179ddc446", nil)
				return builds, err
			},
		},
	}
	client.ExecuteTests(tests, t)
}
