package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/client"
	"github.com/cloudfoundry/go-cfclient/v3/testutil"

	"github.com/stretchr/testify/require"
)

func TestManifests(t *testing.T) {
	g := testutil.NewObjectJSONGenerator()
	manifest := g.Manifest().JSON

	tests := []client.RouteTest{
		{
			Description: "Generate app manifest",
			Route: testutil.MockRoute{
				Method:   "GET",
				Endpoint: "/v3/apps/389f0d73-04ee-455b-b63c-513c7c78d5ff/manifest",
				Output:   g.Single(manifest),
				Status:   http.StatusOK},
			Action: func(c *client.Client, t *testing.T) (any, error) {
				actual, err := c.Manifests.Generate(context.Background(), "389f0d73-04ee-455b-b63c-513c7c78d5ff")
				require.NoError(t, err)
				require.Equal(t, manifest, actual)
				return nil, nil
			},
		},
	}
	client.ExecuteTests(tests, t)
}
