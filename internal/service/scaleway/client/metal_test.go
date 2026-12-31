package client

import (
	"context"
	"errors"
	"net/http"
	"testing"

	baremetal "github.com/scaleway/scaleway-sdk-go/api/baremetal/v1"
	"github.com/scaleway/scaleway-sdk-go/scw"
	"go.uber.org/mock/gomock"

	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/client/mock_client"
)

func TestMatchOSVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		catalogVersion string
		version        string
		wantMatch      bool
	}{
		{
			name:           "exact version",
			catalogVersion: "24.04",
			version:        "24.04",
			wantMatch:      true,
		},
		{
			name:           "short version with LTS suffix",
			catalogVersion: "24.04 LTS (Noble Numbat)",
			version:        "24.04",
			wantMatch:      true,
		},
		{
			name:           "short version with release name suffix",
			catalogVersion: "26.04 LTS (Resolute Raccoon)",
			version:        "26.04",
			wantMatch:      true,
		},
		{
			name:           "full catalog version requested",
			catalogVersion: "24.04 LTS (Noble Numbat)",
			version:        "24.04 LTS (Noble Numbat)",
			wantMatch:      true,
		},
		{
			name:           "different version",
			catalogVersion: "24.04 LTS (Noble Numbat)",
			version:        "26.04",
			wantMatch:      false,
		},
		{
			name:           "prefix without separator",
			catalogVersion: "26.04 LTS (Resolute Raccoon)",
			version:        "26.0",
			wantMatch:      false,
		},
		{
			name:           "shorter version",
			catalogVersion: "24.04",
			version:        "24",
			wantMatch:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := matchOSVersion(tt.catalogVersion, tt.version); got != tt.wantMatch {
				t.Errorf("matchOSVersion(%q, %q) = %v, want %v", tt.catalogVersion, tt.version, got, tt.wantMatch)
			}
		})
	}
}

func TestClient_FindMetalServer(t *testing.T) {
	t.Parallel()

	// Elastic Metal zones of the SDK, without nl-ams-2 to simulate a zone
	// dropped from the zone list of the SDK while servers still run there.
	metalZones := []scw.Zone{scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneNlAms1, scw.ZonePlWaw2, scw.ZonePlWaw3}
	tags := []string{"caps-namespace=default", "caps-scalewaymachine=m"}
	server := &baremetal.Server{ID: "server", Tags: tags}

	tests := []struct {
		name               string
		standaloneMachines bool
		zone               scw.Zone
		listErr            error
		wantServer         bool
		wantZoneNotServed  bool
		wantErr            bool
	}{
		{
			// The server was ordered in standalone mode, the machines of the
			// cluster were attached to a Private Network since: the server
			// must still be found to be deleted.
			name:       "zone of another region, not standalone",
			zone:       scw.ZoneNlAms1,
			wantServer: true,
		},
		{
			name:       "zone dropped from the SDK zone list, served by the API",
			zone:       scw.ZoneNlAms2,
			wantServer: true,
		},
		{
			name:              "unknown zone rejected by the API",
			zone:              scw.ZoneFrPar3,
			listErr:           &scw.ResourceNotFoundError{Resource: "zone"},
			wantZoneNotServed: true,
			wantErr:           true,
		},
		{
			name:              "unknown zone rejected by the API with a 4xx",
			zone:              scw.ZoneFrPar3,
			listErr:           &scw.ResponseError{StatusCode: http.StatusBadRequest},
			wantZoneNotServed: true,
			wantErr:           true,
		},
		{
			// A server-side error may hide an existing server: it must not be
			// reported as a zone not served, which would drop the finalizer.
			name:    "unknown zone, server-side error",
			zone:    scw.ZoneFrPar3,
			listErr: &scw.ResponseError{StatusCode: http.StatusInternalServerError},
			wantErr: true,
		},
		{
			name:    "known zone rejected by the API",
			zone:    scw.ZoneFrPar2,
			listErr: &scw.ResourceNotFoundError{Resource: "zone"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			metalMock := mock_client.NewMockMetalAPI(mockCtrl)
			metalMock.EXPECT().Zones().Return(metalZones).AnyTimes()
			metalMock.EXPECT().ListServers(gomock.Any(), gomock.Any()).DoAndReturn(
				func(req *baremetal.ListServersRequest, _ ...scw.RequestOption) (*baremetal.ListServersResponse, error) {
					if req.Zone != tt.zone {
						t.Errorf("ListServers() zone = %s, want %s", req.Zone, tt.zone)
					}
					if tt.listErr != nil {
						return nil, tt.listErr
					}

					return &baremetal.ListServersResponse{Servers: []*baremetal.Server{server}}, nil
				})

			c := &Client{
				region:             scw.RegionFrPar,
				standaloneMachines: tt.standaloneMachines,
				metal:              metalMock,
			}

			got, err := c.FindMetalServer(context.TODO(), tt.zone, tags)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Client.FindMetalServer() error = %v, wantErr %v", err, tt.wantErr)
			}
			if IsZoneNotServedError(err) != tt.wantZoneNotServed {
				t.Errorf("Client.FindMetalServer() error = %v, want zone not served %v", err, tt.wantZoneNotServed)
			}
			if tt.wantServer && got != server {
				t.Errorf("Client.FindMetalServer() = %v, want %v", got, server)
			}
			if tt.listErr != nil && !tt.wantZoneNotServed && !errors.Is(err, tt.listErr) {
				t.Errorf("Client.FindMetalServer() error = %v, want it to wrap %v", err, tt.listErr)
			}
		})
	}
}
