package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/client"
	"github.com/cloudfoundry/go-cfclient/v3/testutil"
)

func TestAppFeatures(t *testing.T) {
	g := testutil.NewObjectJSONGenerator()
	appFeature := g.AppFeature().JSON

	tests := []client.RouteTest{
		{
			Description: "Get SSH app feature",
			Route: testutil.MockRoute{
				Method:   "GET",
				Endpoint: "/v3/apps/1cb006ee-fb05-47e1-b541-c34179ddc446/features/ssh",
				Output:   g.Single(appFeature),
				Status:   http.StatusOK},
			Expected: appFeature,
			Action: func(c *client.Client, t *testing.T) (any, error) {
				return c.AppFeatures.GetSSH(context.Background(), "1cb006ee-fb05-47e1-b541-c34179ddc446")
			},
		},
		{
			Description: "List all app features",
			Route: testutil.MockRoute{
				Method:   "GET",
				Endpoint: "/v3/apps/1cb006ee-fb05-47e1-b541-c34179ddc446/features",
				Output:   g.SinglePaged(appFeature),
				Status:   http.StatusOK},
			Expected: g.Array(appFeature),
			Action: func(c *client.Client, t *testing.T) (any, error) {
				f, _, err := c.AppFeatures.List(context.Background(), "1cb006ee-fb05-47e1-b541-c34179ddc446")
				return f, err
			},
		},
		{
			Description: "Update SSH app feature",
			Route: testutil.MockRoute{
				Method:   "PATCH",
				Endpoint: "/v3/apps/1cb006ee-fb05-47e1-b541-c34179ddc446/features/ssh",
				Output:   g.Single(appFeature),
				Status:   http.StatusOK,
				PostForm: `{ "enabled": false }`,
			},
			Expected: appFeature,
			Action: func(c *client.Client, t *testing.T) (any, error) {
				return c.AppFeatures.UpdateSSH(context.Background(), "1cb006ee-fb05-47e1-b541-c34179ddc446", false)
			},
		},
	}
	client.ExecuteTests(tests, t)
}
