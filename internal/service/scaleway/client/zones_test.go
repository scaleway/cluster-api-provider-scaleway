package client

import (
	"reflect"
	"testing"

	"github.com/scaleway/scaleway-sdk-go/scw"
	"go.uber.org/mock/gomock"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/client/mock_client"
)

func TestClient_GetZoneOrDefault(t *testing.T) {
	t.Parallel()
	type fields struct {
		region scw.Region
	}
	type args struct {
		zone string
	}
	tests := []struct {
		name    string
		fields  fields
		args    args
		want    scw.Zone
		wantErr bool
	}{
		{
			name: "return default zone",
			fields: fields{
				region: scw.RegionFrPar,
			},
			args: args{},
			want: scw.ZoneFrPar1,
		},
		{
			name: "invalid zone",
			fields: fields{
				region: scw.RegionFrPar,
			},
			args: args{
				zone: "invalid-zone",
			},
			wantErr: true,
		},
		{
			name: "provided zone",
			fields: fields{
				region: scw.RegionFrPar,
			},
			args: args{
				zone: "fr-par-3",
			},
			want: scw.ZoneFrPar3,
		},
		{
			// GetZoneOrDefault does not enforce that zone must be in the same
			// region as the client's region. This should be validated using validateZone.
			name: "zone in another region",
			fields: fields{
				region: scw.RegionFrPar,
			},
			args: args{
				zone: "nl-ams-1",
			},
			want: scw.ZoneNlAms1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			instanceMock := mock_client.NewMockInstanceAPI(mockCtrl)
			instanceMock.EXPECT().Zones().Return([]scw.Zone{scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3, scw.ZoneNlAms1}).AnyTimes()

			c := &Client{
				region:   tt.fields.region,
				instance: instanceMock,
			}
			got, err := c.GetZoneOrDefault(tt.args.zone)
			if (err != nil) != tt.wantErr {
				t.Errorf("Client.GetZoneOrDefault() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Client.GetZoneOrDefault() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestClient_GetZoneOrDefaultForMachine tests that the default zone is the first zone of the region
// served by the machine type product (e.g. pl-waw-2 for Elastic Metal, not pl-waw-1).
func TestClient_GetZoneOrDefaultForMachine(t *testing.T) {
	t.Parallel()

	// Zone lists of the SDK v1.44.0: Elastic Metal is not served in
	// fr-par-3, nl-ams-3, pl-waw-1 and it-mil-1.
	metalZones := []scw.Zone{scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZonePlWaw2, scw.ZonePlWaw3}
	instanceZones := []scw.Zone{scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3, scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3, scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3, scw.ZoneItMil1}

	tests := []struct {
		name        string
		region      scw.Region
		machineType infrav1.MachineType
		zone        string
		want        scw.Zone
		wantErr     bool
	}{
		{
			name:        "provided zone",
			region:      scw.RegionFrPar,
			machineType: infrav1.MachineTypeElasticMetal,
			zone:        "fr-par-2",
			want:        scw.ZoneFrPar2,
		},
		{
			name:        "invalid zone",
			region:      scw.RegionFrPar,
			machineType: infrav1.MachineTypeElasticMetal,
			zone:        "invalid-zone",
			wantErr:     true,
		},
		{
			name:        "instance machine, no zone",
			region:      scw.RegionFrPar,
			machineType: infrav1.MachineTypeInstance,
			want:        scw.ZoneFrPar1,
		},
		{
			name:        "elastic-metal machine, no zone",
			region:      scw.RegionFrPar,
			machineType: infrav1.MachineTypeElasticMetal,
			want:        scw.ZoneFrPar1,
		},
		{
			// Elastic Metal is not served in pl-waw-1: the default zone of
			// an elastic-metal machine is the first Elastic Metal zone of the
			// region, not the first zone of the region.
			name:        "elastic-metal machine, no zone, region not served in its first zone",
			region:      scw.RegionPlWaw,
			machineType: infrav1.MachineTypeElasticMetal,
			want:        scw.ZonePlWaw2,
		},
		{
			name:        "instance machine, no zone, region not served in its first zone by the product",
			region:      scw.RegionPlWaw,
			machineType: infrav1.MachineTypeInstance,
			want:        scw.ZonePlWaw1,
		},
		{
			// Elastic Metal serves no zone in the it-mil region: the
			// default zone of the region is returned, and the machine fails
			// zone validation when it is reconciled.
			name:        "elastic-metal machine, no zone, product not available in the region",
			region:      scw.RegionItMil,
			machineType: infrav1.MachineTypeElasticMetal,
			want:        scw.ZoneItMil1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			instanceMock := mock_client.NewMockInstanceAPI(mockCtrl)
			instanceMock.EXPECT().Zones().Return(instanceZones).AnyTimes()

			metalMock := mock_client.NewMockMetalAPI(mockCtrl)
			metalMock.EXPECT().Zones().Return(metalZones).AnyTimes()

			c := &Client{
				region:   tt.region,
				instance: instanceMock,
				metal:    metalMock,
			}
			got, err := c.GetZoneOrDefaultForMachine(tt.zone, tt.machineType)
			if (err != nil) != tt.wantErr {
				t.Errorf("Client.GetZoneOrDefaultForMachine() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("Client.GetZoneOrDefaultForMachine() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClient_GetZones(t *testing.T) {
	t.Parallel()
	type fields struct {
		region scw.Region
	}
	tests := []struct {
		name   string
		fields fields
		want   []scw.Zone
		expect func(i *mock_client.MockInstanceAPIMockRecorder)
	}{
		{
			name: "fr-par",
			fields: fields{
				region: scw.RegionFrPar,
			},
			want: []scw.Zone{scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3},
			expect: func(i *mock_client.MockInstanceAPIMockRecorder) {
				i.Zones().Return([]scw.Zone{
					scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3,
					scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3,
					scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3,
				})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			instanceMock := mock_client.NewMockInstanceAPI(mockCtrl)

			tt.expect(instanceMock.EXPECT())

			c := &Client{
				region:   tt.fields.region,
				instance: instanceMock,
			}
			if got := c.GetZones(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Client.GetZones() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClient_validateMachineZone(t *testing.T) {
	t.Parallel()

	allZones := []scw.Zone{
		scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3,
		scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3,
		scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3,
	}

	tests := []struct {
		name               string
		region             scw.Region
		standaloneMachines bool
		zone               scw.Zone
		wantErr            bool
	}{
		{
			// The product lists no zone in the client region (e.g. a lagging SDK): its default
			// zone is still accepted, for standalone machines as for Private Network ones.
			name:               "default zone of a region the product does not list, standalone machines",
			region:             scw.RegionItMil,
			standaloneMachines: true,
			zone:               scw.ZoneItMil1,
		},
		{
			name:   "default zone of a region the product does not list, machines attached to a Private Network",
			region: scw.RegionItMil,
			zone:   scw.ZoneItMil1,
		},
		{
			name: "zone in the region of the client",
			zone: scw.ZoneFrPar2,
		},
		{
			name:    "zone in another region, machines attached to a Private Network",
			zone:    scw.ZoneNlAms1,
			wantErr: true,
		},
		{
			// Machines not attached to a Private Network use public
			// connectivity only: their zone can be in any region.
			name:               "zone in another region, standalone machines",
			standaloneMachines: true,
			zone:               scw.ZoneNlAms1,
		},
		{
			name:               "zone not served by the product API, standalone machines",
			standaloneMachines: true,
			zone:               scw.Zone("xx-xxx-1"),
			wantErr:            true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			instanceMock := mock_client.NewMockInstanceAPI(mockCtrl)
			instanceMock.EXPECT().Zones().Return(allZones).AnyTimes()

			region := tt.region
			if region == "" {
				region = scw.RegionFrPar
			}

			c := &Client{
				region:             region,
				instance:           instanceMock,
				standaloneMachines: tt.standaloneMachines,
			}

			err := c.validateMachineZone(c.instance, tt.zone)
			if (err != nil) != tt.wantErr {
				t.Errorf("Client.validateMachineZone() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestClient_GetAllZones(t *testing.T) {
	t.Parallel()
	type fields struct {
		region scw.Region
	}
	tests := []struct {
		name   string
		fields fields
		want   []scw.Zone
		expect func(i *mock_client.MockInstanceAPIMockRecorder)
	}{
		{
			name: "zones of all regions",
			fields: fields{
				region: scw.RegionFrPar,
			},
			want: []scw.Zone{
				scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3,
				scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3,
				scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3,
			},
			expect: func(i *mock_client.MockInstanceAPIMockRecorder) {
				i.Zones().Return([]scw.Zone{
					scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3,
					scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3,
					scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3,
				})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			instanceMock := mock_client.NewMockInstanceAPI(mockCtrl)

			tt.expect(instanceMock.EXPECT())

			c := &Client{
				region:   tt.fields.region,
				instance: instanceMock,
			}
			if got := c.GetAllZones(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Client.GetAllZones() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClient_validateZone(t *testing.T) {
	t.Parallel()

	allZones := []scw.Zone{
		scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3,
		scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3,
		scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3,
	}

	tests := []struct {
		name         string
		productZones []scw.Zone
		zone         scw.Zone
		wantErr      string
	}{
		{
			name:         "zone in the region of the client",
			productZones: allZones,
			zone:         scw.ZoneFrPar2,
		},
		{
			name:         "zone in another region",
			productZones: allZones,
			zone:         scw.ZoneNlAms1,
			wantErr:      "zone nl-ams-1 must be one of the following zones ([fr-par-1 fr-par-2 fr-par-3])",
		},
		{
			name:         "zone not served by the product API",
			productZones: allZones,
			zone:         scw.Zone("xx-xxx-1"),
			wantErr:      "zone xx-xxx-1 is not served by the product API, it must be one of the following zones ([fr-par-1 fr-par-2 fr-par-3])",
		},
		{
			// The product lists no zone in the region of the client: its
			// default zone is accepted, e.g. Load Balancers in it-mil-1,
			// which the SDK does not list.
			name:         "product with no zone in the region of the client, default zone",
			productZones: []scw.Zone{scw.ZoneNlAms1, scw.ZoneNlAms2},
			zone:         scw.ZoneFrPar1,
		},
		{
			name:         "product with no zone in the region of the client, other zone of the region",
			productZones: []scw.Zone{scw.ZoneNlAms1, scw.ZoneNlAms2},
			zone:         scw.ZoneFrPar2,
			wantErr:      "zone fr-par-2 is not served by the product API, it must be one of the following zones ([fr-par-1])",
		},
		{
			name:         "product with no zone in the region of the client, zone in another region",
			productZones: []scw.Zone{scw.ZoneNlAms1, scw.ZoneNlAms2},
			zone:         scw.ZoneNlAms1,
			wantErr:      "zone nl-ams-1 must be one of the following zones ([fr-par-1])",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			instanceMock := mock_client.NewMockInstanceAPI(mockCtrl)
			instanceMock.EXPECT().Zones().Return(tt.productZones).AnyTimes()

			c := &Client{
				region:   scw.RegionFrPar,
				instance: instanceMock,
			}

			err := c.validateZone(c.instance, tt.zone)
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("Client.validateZone() unexpected error = %v", err)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("Client.validateZone() error = %v, wantErr %q", err, tt.wantErr)
			}
			if !IsZoneNotServedError(err) {
				t.Errorf("Client.validateZone() error = %v, want an ErrZoneNotServed error", err)
			}
		})
	}
}

func TestClient_validateMachineZone_standalone(t *testing.T) {
	t.Parallel()

	allZones := []scw.Zone{
		scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3,
		scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3,
		scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3,
	}

	tests := []struct {
		name    string
		region  scw.Region
		zone    scw.Zone
		wantErr string
	}{
		{
			name: "zone in another region",
			zone: scw.ZoneNlAms1,
		},
		{
			name:    "zone not served by the product API",
			zone:    scw.Zone("xx-xxx-1"),
			wantErr: "zone xx-xxx-1 is not served by the product API, it must be one of the following zones ([fr-par-1 fr-par-2 fr-par-3 nl-ams-1 nl-ams-2 nl-ams-3 pl-waw-1 pl-waw-2 pl-waw-3])",
		},
		{
			// The product lists no zone in the region of the client: its
			// default zone is accepted, as the zone lists of the SDK may lag
			// behind the zones actually served by the product.
			name:   "product with no zone in the region of the client, default zone",
			region: scw.RegionItMil,
			zone:   scw.ZoneItMil1,
		},
		{
			name:    "product with no zone in the region of the client, other zone of the region",
			region:  scw.RegionItMil,
			zone:    scw.Zone("it-mil-2"),
			wantErr: "zone it-mil-2 is not served by the product API, it must be one of the following zones ([fr-par-1 fr-par-2 fr-par-3 nl-ams-1 nl-ams-2 nl-ams-3 pl-waw-1 pl-waw-2 pl-waw-3])",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			instanceMock := mock_client.NewMockInstanceAPI(mockCtrl)
			instanceMock.EXPECT().Zones().Return(allZones).AnyTimes()

			region := tt.region
			if region == "" {
				region = scw.RegionFrPar
			}

			c := &Client{
				region:             region,
				instance:           instanceMock,
				standaloneMachines: true,
			}

			err := c.validateMachineZone(c.instance, tt.zone)
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("Client.validateMachineZone() unexpected error = %v", err)
				}
				return
			}
			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("Client.validateMachineZone() error = %v, wantErr %q", err, tt.wantErr)
			}
			if !IsZoneNotServedError(err) {
				t.Errorf("Client.validateMachineZone() error = %v, want an ErrZoneNotServed error", err)
			}
		})
	}
}

func TestClient_GetMachineZones(t *testing.T) {
	t.Parallel()

	instanceZones := []scw.Zone{
		scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3,
		scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3,
		scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3,
	}
	// nl-ams-4 is not an Instance zone, to check Elastic Metal zones are
	// allowed even when Instances are not listed there.
	metalZones := []scw.Zone{scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneNlAms1, scw.Zone("nl-ams-4"), scw.ZonePlWaw2}

	tests := []struct {
		name               string
		region             scw.Region
		standaloneMachines bool
		want               []scw.Zone
	}{
		{
			name:   "zones of the region",
			region: scw.RegionNlAms,
			want:   []scw.Zone{scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3, scw.Zone("nl-ams-4")},
		},
		{
			name:               "standalone machines, zones of all regions",
			region:             scw.RegionNlAms,
			standaloneMachines: true,
			want: []scw.Zone{
				scw.ZoneFrPar1, scw.ZoneFrPar2, scw.ZoneFrPar3,
				scw.ZoneNlAms1, scw.ZoneNlAms2, scw.ZoneNlAms3, scw.Zone("nl-ams-4"),
				scw.ZonePlWaw1, scw.ZonePlWaw2, scw.ZonePlWaw3,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)

			instanceMock := mock_client.NewMockInstanceAPI(mockCtrl)
			instanceMock.EXPECT().Zones().Return(instanceZones).AnyTimes()

			metalMock := mock_client.NewMockMetalAPI(mockCtrl)
			metalMock.EXPECT().Zones().Return(metalZones).AnyTimes()

			c := &Client{
				region:             tt.region,
				standaloneMachines: tt.standaloneMachines,
				instance:           instanceMock,
				metal:              metalMock,
			}
			if got := c.GetMachineZones(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Client.GetMachineZones() = %v, want %v", got, tt.want)
			}
		})
	}
}
