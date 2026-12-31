package v1alpha1

import (
	"reflect"
	"testing"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1" //nolint:staticcheck
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
)

func Test_ptrIfNotZero(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		v    string
		want *string
	}{
		{
			name: "empty value",
			v:    "",
			want: nil,
		},
		{
			name: "value not empty",
			v:    "test",
			want: new("test"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ptrIfNotZero(tt.v)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ptrIfNotZero() = %v, want %v", got, tt.want)
			}
		})
	}
}

// ScalewayClusters.
var (
	v1alpha1PrivateScalewayCluster = &ScalewayCluster{
		Spec: ScalewayClusterSpec{
			ProjectID:          "11111111-1111-1111-1111-111111111111",
			Region:             "fr-par",
			ScalewaySecretName: "scaleway-secret",
			FailureDomains:     []string{"fr-par-1", "fr-par-2", "fr-par-3"},
			ControlPlaneEndpoint: clusterv1beta1.APIEndpoint{
				Host: "testing-cluster.33333333-3333-3333-3333-333333333333.internal",
				Port: 6443,
			},
			Network: &NetworkSpec{
				ControlPlaneLoadBalancer: &ControlPlaneLoadBalancerSpec{
					LoadBalancerSpec: LoadBalancerSpec{
						Zone:      new("fr-par-2"),
						Type:      new("LB-S"),
						IP:        new("11.11.11.11"),
						PrivateIP: new("10.0.0.1"),
					},
					AllowedRanges: []CIDR{
						CIDR("10.0.0.0/8"),
						CIDR("0.0.0.0/0"),
					},
					Private: new(true),
				},
				ControlPlaneExtraLoadBalancers: []LoadBalancerSpec{
					{
						Zone:      new("fr-par-1"),
						Type:      new("LB-M"),
						IP:        new("22.22.22.22"),
						PrivateIP: new("10.0.0.2"),
					},
					{
						Zone:      new("fr-par-3"),
						Type:      new("LB-L"),
						IP:        new("33.33.33.33"),
						PrivateIP: new("10.0.0.3"),
					},
				},
				ControlPlanePrivateDNS: &ControlPlanePrivateDNSSpec{
					Name: "testing-cluster",
				},
				PrivateNetwork: &PrivateNetworkSpec{
					PrivateNetworkParams: PrivateNetworkParams{
						ID:     new("22222222-2222-2222-2222-222222222222"),
						VPCID:  new("33333333-3333-3333-3333-333333333333"),
						Subnet: new("192.168.0.0/16"),
					},
					Enabled: true,
				},
				PublicGateways: []PublicGatewaySpec{
					{
						Type: new("PGW-M"),
						IP:   new("44.44.44.44"),
						Zone: new("fr-par-1"),
					},
					{
						Type: new("PGW-S"),
						IP:   new("55.55.55.55"),
						Zone: new("fr-par-2"),
					},
				},
			},
		},
		Status: ScalewayClusterStatus{
			Ready: true,
		},
	}
	v1alpha2PrivateScalewayCluster = &infrav1.ScalewayCluster{
		Spec: infrav1.ScalewayClusterSpec{
			ProjectID:          infrav1.UUID("11111111-1111-1111-1111-111111111111"),
			Region:             infrav1.ScalewayRegion("fr-par"),
			ScalewaySecretName: "scaleway-secret",
			FailureDomains:     []infrav1.ScalewayZone{"fr-par-1", "fr-par-2", "fr-par-3"},
			ControlPlaneEndpoint: clusterv1.APIEndpoint{
				Host: "testing-cluster.33333333-3333-3333-3333-333333333333.internal",
				Port: 6443,
			},
			Network: infrav1.ScalewayClusterNetwork{
				ControlPlaneLoadBalancer: infrav1.ControlPlaneLoadBalancer{
					LoadBalancer: infrav1.LoadBalancer{
						Zone:      infrav1.ScalewayZone("fr-par-2"),
						Type:      "LB-S",
						IP:        infrav1.IPv4("11.11.11.11"),
						PrivateIP: infrav1.IPv4("10.0.0.1"),
					},
					AllowedRanges: []infrav1.CIDR{
						infrav1.CIDR("10.0.0.0/8"),
						infrav1.CIDR("0.0.0.0/0"),
					},
					Private: new(true),
				},
				ControlPlaneExtraLoadBalancers: []infrav1.LoadBalancer{
					{
						Zone:      infrav1.ScalewayZone("fr-par-1"),
						Type:      "LB-M",
						IP:        infrav1.IPv4("22.22.22.22"),
						PrivateIP: infrav1.IPv4("10.0.0.2"),
					},
					{
						Zone:      infrav1.ScalewayZone("fr-par-3"),
						Type:      "LB-L",
						IP:        infrav1.IPv4("33.33.33.33"),
						PrivateIP: infrav1.IPv4("10.0.0.3"),
					},
				},
				ControlPlaneDNS: infrav1.ControlPlaneDNS{
					Name: "testing-cluster",
				},
				PrivateNetwork: infrav1.PrivateNetworkSpec{
					PrivateNetwork: infrav1.PrivateNetwork{
						ID:     infrav1.UUID("22222222-2222-2222-2222-222222222222"),
						VPCID:  infrav1.UUID("33333333-3333-3333-3333-333333333333"),
						Subnet: infrav1.CIDR("192.168.0.0/16"),
					},
					Enabled: new(true),
				},
				PublicGateways: []infrav1.PublicGateway{
					{
						Type: "PGW-M",
						IP:   infrav1.IPv4("44.44.44.44"),
						Zone: infrav1.ScalewayZone("fr-par-1"),
					},
					{
						Type: "PGW-S",
						IP:   infrav1.IPv4("55.55.55.55"),
						Zone: "fr-par-2",
					},
				},
			},
		},
		Status: infrav1.ScalewayClusterStatus{
			Initialization: infrav1.ScalewayClusterInitializationStatus{
				Provisioned: new(true),
			},
		},
	}

	v1alpha1PublicScalewayCluster = &ScalewayCluster{
		Spec: ScalewayClusterSpec{
			ProjectID:          "11111111-1111-1111-1111-111111111111",
			Region:             "fr-par",
			ScalewaySecretName: "scaleway-secret",
			FailureDomains:     []string{"fr-par-1", "fr-par-2", "fr-par-3"},
			ControlPlaneEndpoint: clusterv1beta1.APIEndpoint{
				Host: "testing-cluster.example.com",
				Port: 6443,
			},
			Network: &NetworkSpec{
				ControlPlaneLoadBalancer: &ControlPlaneLoadBalancerSpec{
					LoadBalancerSpec: LoadBalancerSpec{
						Zone:      new("fr-par-2"),
						Type:      new("LB-S"),
						IP:        new("11.11.11.11"),
						PrivateIP: new("10.0.0.1"),
					},
					AllowedRanges: []CIDR{
						CIDR("10.0.0.0/8"),
						CIDR("0.0.0.0/0"),
					},
				},
				ControlPlaneExtraLoadBalancers: []LoadBalancerSpec{
					{
						Zone:      new("fr-par-1"),
						Type:      new("LB-M"),
						IP:        new("22.22.22.22"),
						PrivateIP: new("10.0.0.2"),
					},
					{
						Zone:      new("fr-par-3"),
						Type:      new("LB-L"),
						IP:        new("33.33.33.33"),
						PrivateIP: new("10.0.0.3"),
					},
				},
				ControlPlaneDNS: &ControlPlaneDNSSpec{
					Name:   "testing-cluster",
					Domain: "example.com",
				},
				PrivateNetwork: &PrivateNetworkSpec{
					PrivateNetworkParams: PrivateNetworkParams{
						ID:     new("22222222-2222-2222-2222-222222222222"),
						VPCID:  new("33333333-3333-3333-3333-333333333333"),
						Subnet: new("192.168.0.0/16"),
					},
					Enabled: true,
				},
				PublicGateways: []PublicGatewaySpec{
					{
						Type: new("PGW-M"),
						IP:   new("44.44.44.44"),
						Zone: new("fr-par-1"),
					},
					{
						Type: new("PGW-S"),
						IP:   new("55.55.55.55"),
						Zone: new("fr-par-2"),
					},
				},
			},
		},
		Status: ScalewayClusterStatus{
			Ready: true,
		},
	}
	v1alpha2PublicScalewayCluster = &infrav1.ScalewayCluster{
		Spec: infrav1.ScalewayClusterSpec{
			ProjectID:          infrav1.UUID("11111111-1111-1111-1111-111111111111"),
			Region:             infrav1.ScalewayRegion("fr-par"),
			ScalewaySecretName: "scaleway-secret",
			FailureDomains:     []infrav1.ScalewayZone{"fr-par-1", "fr-par-2", "fr-par-3"},
			ControlPlaneEndpoint: clusterv1.APIEndpoint{
				Host: "testing-cluster.example.com",
				Port: 6443,
			},
			Network: infrav1.ScalewayClusterNetwork{
				ControlPlaneLoadBalancer: infrav1.ControlPlaneLoadBalancer{
					LoadBalancer: infrav1.LoadBalancer{
						Zone:      infrav1.ScalewayZone("fr-par-2"),
						Type:      "LB-S",
						IP:        infrav1.IPv4("11.11.11.11"),
						PrivateIP: infrav1.IPv4("10.0.0.1"),
					},
					AllowedRanges: []infrav1.CIDR{
						infrav1.CIDR("10.0.0.0/8"),
						infrav1.CIDR("0.0.0.0/0"),
					},
				},
				ControlPlaneExtraLoadBalancers: []infrav1.LoadBalancer{
					{
						Zone:      infrav1.ScalewayZone("fr-par-1"),
						Type:      "LB-M",
						IP:        infrav1.IPv4("22.22.22.22"),
						PrivateIP: infrav1.IPv4("10.0.0.2"),
					},
					{
						Zone:      infrav1.ScalewayZone("fr-par-3"),
						Type:      "LB-L",
						IP:        infrav1.IPv4("33.33.33.33"),
						PrivateIP: infrav1.IPv4("10.0.0.3"),
					},
				},
				ControlPlaneDNS: infrav1.ControlPlaneDNS{
					Name:   "testing-cluster",
					Domain: "example.com",
				},
				PrivateNetwork: infrav1.PrivateNetworkSpec{
					PrivateNetwork: infrav1.PrivateNetwork{
						ID:     infrav1.UUID("22222222-2222-2222-2222-222222222222"),
						VPCID:  infrav1.UUID("33333333-3333-3333-3333-333333333333"),
						Subnet: infrav1.CIDR("192.168.0.0/16"),
					},
					Enabled: new(true),
				},
				PublicGateways: []infrav1.PublicGateway{
					{
						Type: "PGW-M",
						IP:   infrav1.IPv4("44.44.44.44"),
						Zone: infrav1.ScalewayZone("fr-par-1"),
					},
					{
						Type: "PGW-S",
						IP:   infrav1.IPv4("55.55.55.55"),
						Zone: "fr-par-2",
					},
				},
			},
		},
		Status: infrav1.ScalewayClusterStatus{
			Initialization: infrav1.ScalewayClusterInitializationStatus{
				Provisioned: new(true),
			},
		},
	}
)

func TestScalewayCluster_ConvertTo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *ScalewayCluster
		want    *infrav1.ScalewayCluster
		wantErr bool
	}{
		{
			name: "v1alpha1 to v1alpha2, private lb",
			src:  v1alpha1PrivateScalewayCluster,
			want: v1alpha2PrivateScalewayCluster,
		},
		{
			name: "v1alpha1 to v1alpha2, public lb",
			src:  v1alpha1PublicScalewayCluster,
			want: v1alpha2PublicScalewayCluster,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &infrav1.ScalewayCluster{}
			gotErr := tt.src.ConvertTo(dst)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertTo() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertTo() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

func TestScalewayCluster_ConvertFrom(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *infrav1.ScalewayCluster
		want    *ScalewayCluster
		wantErr bool
	}{
		{
			name: "v1alpha2 to v1alpha1, private lb",
			src:  v1alpha2PrivateScalewayCluster,
			want: v1alpha1PrivateScalewayCluster,
		},
		{
			name: "v1alpha2 to v1alpha1, public lb",
			src:  v1alpha2PublicScalewayCluster,
			want: v1alpha1PublicScalewayCluster,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &ScalewayCluster{}
			gotErr := dst.ConvertFrom(tt.src)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertFrom() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertFrom() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

// ScalewayMachines.
var (
	v1alpha1ScalewayMachine = &ScalewayMachine{
		Spec: ScalewayMachineSpec{
			ProviderID:     new("scaleway://instance/fr-par-1/11111111-1111-1111-1111-111111111111"),
			CommercialType: "DEV1-S",
			Image: ImageSpec{
				Name: new("scaleway-image"),
			},
			RootVolume: &RootVolumeSpec{
				Size: new(int64(42)),
				Type: new("block"),
				IOPS: new(int64(15000)),
			},
			AdditionalVolumes: []AdditionalVolume{{
				Size: new(int64(20)),
				Type: new("block"),
				IOPS: new(int64(15000)),
			}},
			PublicNetwork: &PublicNetworkSpec{
				EnableIPv4: new(true),
				EnableIPv6: new(false),
			},
			PlacementGroup: &PlacementGroupSpec{
				Name: new("scaleway-placement-group"),
			},
			SecurityGroup: &SecurityGroupSpec{
				Name: new("scaleway-security-group"),
			},
		},
		Status: ScalewayMachineStatus{
			Ready: true,
		},
	}
	v1alpha2ScalewayMachine = &infrav1.ScalewayMachine{
		Spec: infrav1.ScalewayMachineSpec{
			ProviderID:     "scaleway://instance/fr-par-1/11111111-1111-1111-1111-111111111111",
			CommercialType: "DEV1-S",
			Image: infrav1.Image{
				IDOrName: infrav1.IDOrName{
					Name: "scaleway-image",
				},
			},
			RootVolume: infrav1.RootVolume{
				Size: 42,
				Type: "block",
				IOPS: 15000,
			},
			AdditionalVolumes: []infrav1.AdditionalVolume{{
				Size: 20,
				Type: "block",
				IOPS: 15000,
			}},
			PublicNetwork: infrav1.PublicNetwork{
				EnableIPv4: new(true),
				EnableIPv6: new(false),
			},
			PlacementGroup: infrav1.IDOrName{
				Name: "scaleway-placement-group",
			},
			SecurityGroup: infrav1.IDOrName{
				Name: "scaleway-security-group",
			},
		},
		Status: infrav1.ScalewayMachineStatus{
			Initialization: infrav1.ScalewayMachineInitializationStatus{
				Provisioned: new(true),
			},
		},
	}
)

func TestScalewayMachine_ConvertTo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *ScalewayMachine
		want    *infrav1.ScalewayMachine
		wantErr bool
	}{
		{
			name: "v1alpha1 to v1alpha2",
			src:  v1alpha1ScalewayMachine,
			want: v1alpha2ScalewayMachine,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &infrav1.ScalewayMachine{}
			gotErr := tt.src.ConvertTo(dst)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertTo() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertTo() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

func TestScalewayMachine_ConvertFrom(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *infrav1.ScalewayMachine
		want    *ScalewayMachine
		wantErr bool
	}{
		{
			name: "v1alpha2 to v1alpha1",
			src:  v1alpha2ScalewayMachine,
			want: v1alpha1ScalewayMachine,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &ScalewayMachine{}
			gotErr := dst.ConvertFrom(tt.src)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertFrom() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertFrom() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

// ScalewayManagedClusters.
var (
	v1alpha1ScalewayManagedCluster = &ScalewayManagedCluster{
		Spec: ScalewayManagedClusterSpec{
			Region:             "fr-par",
			ProjectID:          "11111111-1111-1111-1111-111111111111",
			ScalewaySecretName: "scaleway-secret",
			ControlPlaneEndpoint: clusterv1beta1.APIEndpoint{
				Host: "cluster.endpoint.example.com",
				Port: 6443,
			},
			Network: &ManagedNetworkSpec{
				PrivateNetwork: &PrivateNetworkParams{
					ID:     new("22222222-2222-2222-2222-222222222222"),
					VPCID:  new("33333333-3333-3333-3333-333333333333"),
					Subnet: new("192.168.0.0/16"),
				},
				PublicGateways: []PublicGatewaySpec{
					{
						Type: new("PGW-M"),
						IP:   new("44.44.44.44"),
						Zone: new("fr-par-1"),
					},
					{
						Type: new("PGW-S"),
						IP:   new("55.55.55.55"),
						Zone: new("fr-par-2"),
					},
				},
			},
		},
		Status: ScalewayManagedClusterStatus{
			Ready: true,
		},
	}
	v1alpha2ScalewayManagedCluster = &infrav1.ScalewayManagedCluster{
		Spec: infrav1.ScalewayManagedClusterSpec{
			Region:             infrav1.ScalewayRegion("fr-par"),
			ProjectID:          infrav1.UUID("11111111-1111-1111-1111-111111111111"),
			ScalewaySecretName: "scaleway-secret",
			ControlPlaneEndpoint: clusterv1.APIEndpoint{
				Host: "cluster.endpoint.example.com",
				Port: 6443,
			},
			Network: infrav1.ScalewayManagedClusterNetwork{
				PrivateNetwork: infrav1.PrivateNetwork{
					ID:     infrav1.UUID("22222222-2222-2222-2222-222222222222"),
					VPCID:  infrav1.UUID("33333333-3333-3333-3333-333333333333"),
					Subnet: infrav1.CIDR("192.168.0.0/16"),
				},
				PublicGateways: []infrav1.PublicGateway{
					{
						Type: "PGW-M",
						IP:   infrav1.IPv4("44.44.44.44"),
						Zone: infrav1.ScalewayZone("fr-par-1"),
					},
					{
						Type: "PGW-S",
						IP:   infrav1.IPv4("55.55.55.55"),
						Zone: "fr-par-2",
					},
				},
			},
		},
		Status: infrav1.ScalewayManagedClusterStatus{
			Initialization: infrav1.ScalewayManagedClusterInitializationStatus{
				Provisioned: new(true),
			},
		},
	}
)

func TestScalewayManagedCluster_ConvertTo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *ScalewayManagedCluster
		want    *infrav1.ScalewayManagedCluster
		wantErr bool
	}{
		{
			name: "v1alpha1 to v1alpha2",
			src:  v1alpha1ScalewayManagedCluster,
			want: v1alpha2ScalewayManagedCluster,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &infrav1.ScalewayManagedCluster{}
			gotErr := tt.src.ConvertTo(dst)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertTo() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertTo() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

func TestScalewayManagedCluster_ConvertFrom(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *infrav1.ScalewayManagedCluster
		want    *ScalewayManagedCluster
		wantErr bool
	}{
		{
			name: "v1alpha2 to v1alpha1",
			src:  v1alpha2ScalewayManagedCluster,
			want: v1alpha1ScalewayManagedCluster,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &ScalewayManagedCluster{}
			gotErr := dst.ConvertFrom(tt.src)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertFrom() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertFrom() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

// ScalewayManagedControlPlanes.
var (
	v1alpha1ScalewayManagedControlPlane = &ScalewayManagedControlPlane{
		Spec: ScalewayManagedControlPlaneSpec{
			ClusterName:    new("my-cluster"),
			Type:           "kapsule",
			Version:        "1.23.4",
			CNI:            new("cilium"),
			AdditionalTags: []string{"tag1", "tag2"},
			Autoscaler: &AutoscalerSpec{
				ScaleDownDisabled:             new(true),
				ScaleDownDelayAfterAdd:        new("1m"),
				Estimator:                     new("binpacking"),
				Expander:                      new("random"),
				IgnoreDaemonsetsUtilization:   new(true),
				BalanceSimilarNodeGroups:      new(true),
				ExpendablePodsPriorityCutoff:  new(int32(5)),
				ScaleDownUnneededTime:         new("2m"),
				ScaleDownUtilizationThreshold: new("0.1"),
				MaxGracefulTerminationSec:     new(int32(60)),
				SkipNodesWithLocalStorage:     new(false),
				LogLevel:                      new(int32(4)),
			},
			AutoUpgrade: &AutoUpgradeSpec{
				Enabled: true,
				MaintenanceWindow: &MaintenanceWindowSpec{
					StartHour: new(int32(5)),
					Day:       new("monday"),
				},
			},
			FeatureGates:     []string{"fg1", "fg2"},
			AdmissionPlugins: []string{"ap1", "ap2"},
			OpenIDConnect: &OpenIDConnectSpec{
				IssuerURL:      "https://auth.example.com",
				ClientID:       "abcd",
				UsernameClaim:  new("username"),
				UsernamePrefix: new("username-"),
				GroupsClaim:    []string{"group", "gp"},
				GroupsPrefix:   new("group-"),
				RequiredClaim:  []string{"test"},
			},
			APIServerCertSANs: []string{"san1", "san2"},
			OnDelete: &OnDeleteSpec{
				WithAdditionalResources: new(true),
			},
			ACL: &ACLSpec{
				AllowedRanges: []CIDR{"0.0.0.0/0", "10.0.0.0/8"},
			},
			EnablePrivateEndpoint: new(true),
			ControlPlaneEndpoint: clusterv1beta1.APIEndpoint{
				Host: "private.internal",
				Port: 6443,
			},
		},
		Status: ScalewayManagedControlPlaneStatus{
			Ready:                       true,
			Initialized:                 true,
			ExternalManagedControlPlane: true,
			Version:                     new("1.23.4"),
			Versions: []clusterv1beta1.StatusVersion{{
				Version: "1.23.4",
			}},
		},
	}
	v1alpha2ScalewayManagedControlPlane = &infrav1.ScalewayManagedControlPlane{
		Spec: infrav1.ScalewayManagedControlPlaneSpec{
			ClusterName:    "my-cluster",
			Type:           "kapsule",
			Version:        "1.23.4",
			CNI:            "cilium",
			AdditionalTags: []string{"tag1", "tag2"},
			Autoscaler: infrav1.Autoscaler{
				ScaleDownDisabled:             new(true),
				ScaleDownDelayAfterAdd:        "1m",
				Estimator:                     "binpacking",
				Expander:                      "random",
				IgnoreDaemonsetsUtilization:   new(true),
				BalanceSimilarNodeGroups:      new(true),
				ExpendablePodsPriorityCutoff:  new(int32(5)),
				ScaleDownUnneededTime:         "2m",
				ScaleDownUtilizationThreshold: "0.1",
				MaxGracefulTerminationSec:     60,
				SkipNodesWithLocalStorage:     new(false),
				LogLevel:                      new(int32(4)),
			},
			AutoUpgrade: infrav1.AutoUpgrade{
				Enabled: new(true),
				MaintenanceWindow: infrav1.MaintenanceWindow{
					StartHour: new(int32(5)),
					Day:       "monday",
				},
			},
			FeatureGates:     []string{"fg1", "fg2"},
			AdmissionPlugins: []string{"ap1", "ap2"},
			OpenIDConnect: infrav1.OpenIDConnect{
				IssuerURL:      "https://auth.example.com",
				ClientID:       "abcd",
				UsernameClaim:  "username",
				UsernamePrefix: "username-",
				GroupsClaim:    []string{"group", "gp"},
				GroupsPrefix:   "group-",
				RequiredClaim:  []string{"test"},
			},
			APIServerCertSANs: []string{"san1", "san2"},
			OnDelete: infrav1.OnDelete{
				WithAdditionalResources: new(true),
			},
			ACL: &infrav1.ACL{
				AllowedRanges: []infrav1.CIDR{"0.0.0.0/0", "10.0.0.0/8"},
			},
			EnablePrivateEndpoint: new(true),
			ControlPlaneEndpoint: clusterv1.APIEndpoint{
				Host: "private.internal",
				Port: 6443,
			},
		},
		Status: infrav1.ScalewayManagedControlPlaneStatus{
			Versions: []clusterv1.StatusVersion{{
				Version: "1.23.4",
			}},
			Version:                     "1.23.4", //nolint:staticcheck
			ExternalManagedControlPlane: new(true),
			Initialization: infrav1.ScalewayManagedControlPlaneInitializationStatus{
				ControlPlaneInitialized: new(true),
			},
		},
	}
)

func TestScalewayManagedControlPlane_ConvertTo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *ScalewayManagedControlPlane
		want    *infrav1.ScalewayManagedControlPlane
		wantErr bool
	}{
		{
			name: "v1alpha1 to v1alpha2",
			src:  v1alpha1ScalewayManagedControlPlane,
			want: v1alpha2ScalewayManagedControlPlane,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &infrav1.ScalewayManagedControlPlane{}
			gotErr := tt.src.ConvertTo(dst)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertTo() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertTo() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

func TestScalewayManagedControlPlane_ConvertFrom(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *infrav1.ScalewayManagedControlPlane
		want    *ScalewayManagedControlPlane
		wantErr bool
	}{
		{
			name: "v1alpha2 to v1alpha1",
			src:  v1alpha2ScalewayManagedControlPlane,
			want: v1alpha1ScalewayManagedControlPlane,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &ScalewayManagedControlPlane{}
			gotErr := dst.ConvertFrom(tt.src)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertFrom() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertFrom() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

// ScalewayManagedMachinePools
var (
	v1alpha1ScalewayManagedMachinePool = &ScalewayManagedMachinePool{
		Spec: ScalewayManagedMachinePoolSpec{
			NodeType:         "DEV1-S",
			Zone:             "fr-par-1",
			PlacementGroupID: new("11111111-1111-1111-1111-111111111111"),
			Scaling: &ScalingSpec{
				Autoscaling: new(true),
				MinSize:     new(int32(1)),
				MaxSize:     new(int32(10)),
			},
			Autohealing:    new(true),
			AdditionalTags: []string{"tag1", "tag2"},
			KubeletArgs: map[string]string{
				"arg1": "val1",
				"arg2": "val2",
			},
			Labels: map[string]string{
				"test": "value",
			},
			UpgradePolicy: &UpgradePolicySpec{
				MaxUnavailable: new(int32(0)),
				MaxSurge:       new(int32(5)),
			},
			RootVolumeType:   new("sbs_5k"),
			RootVolumeSizeGB: new(int64(42)),
			PublicIPDisabled: new(true),
			SecurityGroupID:  new("22222222-2222-2222-2222-222222222222"),
			ProviderIDList:   []string{"id1", "id2"},
		},
		Status: ScalewayManagedMachinePoolStatus{
			Ready:    true,
			Replicas: 2,
		},
	}
	v1alpha2ScalewayManagedMachinePool = &infrav1.ScalewayManagedMachinePool{
		Spec: infrav1.ScalewayManagedMachinePoolSpec{
			NodeType:         "DEV1-S",
			Zone:             infrav1.ScalewayZone("fr-par-1"),
			PlacementGroupID: infrav1.UUID("11111111-1111-1111-1111-111111111111"),
			Scaling: infrav1.Scaling{
				Autoscaling: new(true),
				MinSize:     new(int32(1)),
				MaxSize:     new(int32(10)),
			},
			Autohealing:    new(true),
			AdditionalTags: []string{"tag1", "tag2"},
			KubeletArgs: map[string]string{
				"arg1": "val1",
				"arg2": "val2",
			},
			Labels: map[string]string{
				"test": "value",
			},
			UpgradePolicy: infrav1.UpgradePolicy{
				MaxUnavailable: new(int32(0)),
				MaxSurge:       new(int32(5)),
			},
			RootVolumeType:   "sbs_5k",
			RootVolumeSizeGB: 42,
			PublicIPDisabled: new(true),
			SecurityGroupID:  infrav1.UUID("22222222-2222-2222-2222-222222222222"),
			ProviderIDList:   []string{"id1", "id2"},
		},
		Status: infrav1.ScalewayManagedMachinePoolStatus{
			Ready: new(true),
			Initialization: infrav1.ScalewayManagedMachinePoolInitializationStatus{
				Provisioned: new(true),
			},
			Replicas: new(int32(2)),
		},
	}
)

func TestScalewayManagedMachinePool_ConvertTo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *ScalewayManagedMachinePool
		want    *infrav1.ScalewayManagedMachinePool
		wantErr bool
	}{
		{
			name: "v1alpha1 to v1alpha2",
			src:  v1alpha1ScalewayManagedMachinePool,
			want: v1alpha2ScalewayManagedMachinePool,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &infrav1.ScalewayManagedMachinePool{}
			gotErr := tt.src.ConvertTo(dst)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertTo() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertTo() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

func TestScalewayManagedMachinePool_ConvertFrom(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *infrav1.ScalewayManagedMachinePool
		want    *ScalewayManagedMachinePool
		wantErr bool
	}{
		{
			name: "v1alpha2 to v1alpha1",
			src:  v1alpha2ScalewayManagedMachinePool,
			want: v1alpha1ScalewayManagedMachinePool,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &ScalewayManagedMachinePool{}
			gotErr := dst.ConvertFrom(tt.src)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertFrom() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertFrom() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

// ScalewayMachineTemplates
var (
	v1alpha1ScalewayMachineTemplate = &ScalewayMachineTemplate{
		Spec: ScalewayMachineTemplateSpec{
			Template: ScalewayMachineTemplateResource{
				Spec: v1alpha1ScalewayMachine.Spec,
			},
		},
	}

	v1alpha2ScalewayMachineTemplate = &infrav1.ScalewayMachineTemplate{
		Spec: infrav1.ScalewayMachineTemplateSpec{
			Template: infrav1.ScalewayMachineTemplateResource{
				Spec: v1alpha2ScalewayMachine.Spec,
			},
		},
	}
)

func TestScalewayMachineTemplate_ConvertTo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *ScalewayMachineTemplate
		want    *infrav1.ScalewayMachineTemplate
		wantErr bool
	}{
		{
			name: "v1alpha1 to v1alpha2",
			src:  v1alpha1ScalewayMachineTemplate,
			want: v1alpha2ScalewayMachineTemplate,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &infrav1.ScalewayMachineTemplate{}
			gotErr := tt.src.ConvertTo(dst)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertTo() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertTo() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

func TestScalewayMachineTemplate_ConvertFrom(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string // description of this test case
		src     *infrav1.ScalewayMachineTemplate
		want    *ScalewayMachineTemplate
		wantErr bool
	}{
		{
			name: "v1alpha2 to v1alpha1",
			src:  v1alpha2ScalewayMachineTemplate,
			want: v1alpha1ScalewayMachineTemplate,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dst := &ScalewayMachineTemplate{}
			gotErr := dst.ConvertFrom(tt.src)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ConvertFrom() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ConvertFrom() succeeded unexpectedly")
			}

			if !reflect.DeepEqual(dst, tt.want) {
				t.Fatalf("Conversion mismatch: expected %+v, got %+v", tt.want, dst)
			}
		})
	}
}

// newElasticMetalMachineSpec returns a v1alpha2 machine spec of an Elastic
// Metal machine, whose type and Elastic Metal spec do not exist in v1alpha1.
func newElasticMetalMachineSpec() infrav1.ScalewayMachineSpec {
	return infrav1.ScalewayMachineSpec{
		ProviderID:     "scaleway://baremetal/fr-par-2/11111111-1111-1111-1111-111111111111",
		Type:           infrav1.MachineTypeElasticMetal,
		CommercialType: "EM-A116X-SSD",
		ElasticMetal: infrav1.ElasticMetalSpec{
			Billing: infrav1.BillingModeMonthly,
			OS: infrav1.ElasticMetalOS{
				Name:    "Ubuntu",
				Version: "26.04",
			},
			SSHKeyIDs: []infrav1.UUID{"aaaaaaa1-1111-1111-1111-111111111111"},
		},
	}
}

// TestScalewayMachine_ElasticMetalRoundTrip checks that an Elastic Metal
// machine, which only exists in v1alpha2, keeps its v1alpha2-only fields when
// it is read and written back through v1alpha1.
func TestScalewayMachine_ElasticMetalRoundTrip(t *testing.T) {
	t.Parallel()

	hub := &infrav1.ScalewayMachine{Spec: newElasticMetalMachineSpec()}
	hub.Name = "machine"
	hub.Annotations = map[string]string{"foo": "bar"}

	spoke := &ScalewayMachine{}
	if err := spoke.ConvertFrom(hub); err != nil {
		t.Fatalf("ConvertFrom() error = %v", err)
	}

	if _, ok := spoke.Annotations[utilconversion.DataAnnotation]; !ok {
		t.Fatalf("ConvertFrom() did not set the %s annotation", utilconversion.DataAnnotation)
	}

	// A v1alpha1 client updates a field that exists in v1alpha1.
	spoke.Spec.CommercialType = "EM-B111X-SATA"

	got := &infrav1.ScalewayMachine{}
	if err := spoke.ConvertTo(got); err != nil {
		t.Fatalf("ConvertTo() error = %v", err)
	}

	want := newElasticMetalMachineSpec()
	want.CommercialType = "EM-B111X-SATA"

	if !reflect.DeepEqual(got.Spec, want) {
		t.Errorf("ConvertTo() spec = %+v, want %+v", got.Spec, want)
	}

	if !reflect.DeepEqual(got.Annotations, map[string]string{"foo": "bar"}) {
		t.Errorf("ConvertTo() annotations = %v, want the conversion annotation removed", got.Annotations)
	}
}

// TestScalewayMachine_InstanceNoConversionAnnotation checks that instance
// machines, which convert without loss, get no conversion annotation.
func TestScalewayMachine_InstanceNoConversionAnnotation(t *testing.T) {
	t.Parallel()

	hub := &infrav1.ScalewayMachine{Spec: infrav1.ScalewayMachineSpec{
		Type:           infrav1.MachineTypeInstance,
		CommercialType: "DEV1-S",
	}}

	spoke := &ScalewayMachine{}
	if err := spoke.ConvertFrom(hub); err != nil {
		t.Fatalf("ConvertFrom() error = %v", err)
	}

	if _, ok := spoke.Annotations[utilconversion.DataAnnotation]; ok {
		t.Errorf("ConvertFrom() set the %s annotation on an instance machine", utilconversion.DataAnnotation)
	}
}

func TestScalewayMachineTemplate_ElasticMetalRoundTrip(t *testing.T) {
	t.Parallel()

	hub := &infrav1.ScalewayMachineTemplate{}
	hub.Name = "template"
	hub.Spec.Template.Spec = newElasticMetalMachineSpec()

	spoke := &ScalewayMachineTemplate{}
	if err := spoke.ConvertFrom(hub); err != nil {
		t.Fatalf("ConvertFrom() error = %v", err)
	}

	got := &infrav1.ScalewayMachineTemplate{}
	if err := spoke.ConvertTo(got); err != nil {
		t.Fatalf("ConvertTo() error = %v", err)
	}

	if !reflect.DeepEqual(got.Spec, hub.Spec) {
		t.Errorf("ConvertTo() spec = %+v, want %+v", got.Spec, hub.Spec)
	}

	if _, ok := got.Annotations[utilconversion.DataAnnotation]; ok {
		t.Errorf("ConvertTo() kept the %s annotation", utilconversion.DataAnnotation)
	}
}
