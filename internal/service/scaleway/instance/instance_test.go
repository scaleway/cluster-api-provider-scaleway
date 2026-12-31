package instance

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"testing"

	. "github.com/onsi/gomega"

	"github.com/scaleway/scaleway-sdk-go/api/block/v1"
	"github.com/scaleway/scaleway-sdk-go/api/instance/v1"
	"github.com/scaleway/scaleway-sdk-go/api/ipam/v1"
	"github.com/scaleway/scaleway-sdk-go/api/lb/v1"
	"github.com/scaleway/scaleway-sdk-go/scw"
	"go.uber.org/mock/gomock"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/scope"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/client"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/client/mock_client"
	servicelb "github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/lb"
)

const (
	extraVolumeID    = "22222222-2222-2222-2222-222222222222"
	blockVolumeID    = "33333333-3333-3333-3333-333333333333"
	localVolumeID    = "44444444-4444-4444-4444-444444444444"
	bootVolumeID     = "11111111-1111-1111-1111-111111111111"
	privateNetworkID = "11111111-1111-1111-1111-111111111111"
	privateNICID     = "11111111-1111-1111-1111-111111111111"
	frontendID       = "11111111-1111-1111-1111-111111111111"
	frontendID2      = "22222222-2222-2222-2222-222222222222"
	backendID        = "11111111-1111-1111-1111-111111111111"
	backendID2       = "22222222-2222-2222-2222-222222222222"
	serverID         = "11111111-1111-1111-1111-111111111111"
	imageID          = "11111111-1111-1111-1111-111111111111"
	ipv4ID           = "11111111-1111-1111-1111-111111111111"
	ipv6ID           = "11111111-1111-1111-1111-111111111111"
	lbID             = "11111111-1111-1111-1111-111111111111"
	lbACLID          = "11111111-1111-1111-1111-111111111111"

	cloudInitBootstrap = `#cloud-config

bootcmd:
  - echo [[[ .NodeIP ]]]
`
	cloudInitData = `#cloud-config

bootcmd:
  - echo 10.0.0.1
`
)

func TestService_Reconcile(t *testing.T) {
	t.Parallel()
	type fields struct {
		Machine *scope.Machine
	}
	type args struct {
		ctx context.Context
	}
	tests := []struct {
		name    string
		fields  fields
		args    args
		wantErr bool
		expect  func(i *mock_client.MockInterfaceMockRecorder)
		objects []runtime.Object
		asserts func(g *WithT, m *scope.Machine)
	}{
		{
			name: "create control-plane machine",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
							Labels:    map[string]string{clusterv1.MachineControlPlaneLabel: ""},
						},
						Spec: clusterv1.MachineSpec{
							FailureDomain: "fr-par-1",
							Bootstrap: clusterv1.Bootstrap{
								DataSecretName: new("bootstrap"),
							},
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
						Spec: infrav1.ScalewayMachineSpec{
							CommercialType: "DEV1-S",
							Image: infrav1.Image{
								IDOrName: infrav1.IDOrName{
									ID: imageID,
								},
							},
							PublicNetwork: infrav1.PublicNetwork{
								EnableIPv4: new(true),
								EnableIPv6: new(true),
							},
							RootVolume: infrav1.RootVolume{
								Size: 42,
							},
						},
					},
					Cluster: &scope.Cluster{
						ScalewayCluster: &infrav1.ScalewayCluster{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster",
								Namespace: "default",
							},
							Spec: infrav1.ScalewayClusterSpec{
								Network: infrav1.ScalewayClusterNetwork{
									PrivateNetwork: infrav1.PrivateNetworkSpec{
										Enabled: new(true),
									},
									ControlPlaneLoadBalancer: infrav1.ControlPlaneLoadBalancer{
										AdditionalPorts: []infrav1.LoadBalancerPort{{
											Port:       9345,
											TargetPort: 9345,
										}},
									},
								},
							},
							Status: infrav1.ScalewayClusterStatus{
								Network: infrav1.ScalewayClusterNetworkStatus{
									PrivateNetworkID: privateNetworkID,
								},
							},
						},
					},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			objects: []runtime.Object{
				&corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "bootstrap",
						Namespace: "default",
					},
					Data: map[string][]byte{
						"value": []byte(cloudInitBootstrap),
					},
				},
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-1", infrav1.MachineTypeInstance).Return(scw.ZoneFrPar1, nil)
				i.FindServer(gomock.Any(), scw.ZoneFrPar1, tags).Return(nil, client.ErrNoItemFound)
				i.CreateServer(
					gomock.Any(),
					scw.ZoneFrPar1,
					"machine",
					"DEV1-S",
					imageID,
					nil,
					nil,
					42*scw.GB,
					instance.VolumeVolumeTypeSbsVolume,
					nil,
					tags,
				).Return(&instance.Server{
					Name:     "machine",
					Hostname: "machine",
					ID:       serverID,
					Zone:     scw.ZoneFrPar1,
					State:    instance.ServerStateStopped,
				}, nil)
				i.FindIPs(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.IP{}, nil)
				i.CreateIP(gomock.Any(), scw.ZoneFrPar1, instance.IPTypeRoutedIPv4, tags).Return(&instance.IP{
					ID:      ipv4ID,
					Address: net.IPv4(42, 42, 42, 42),
				}, nil)
				i.CreateIP(gomock.Any(), scw.ZoneFrPar1, instance.IPTypeRoutedIPv6, tags).Return(&instance.IP{
					ID:      ipv6ID,
					Address: net.IP{42, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 42},
				}, nil)
				i.UpdateServerPublicIPs(gomock.Any(), scw.ZoneFrPar1, serverID, []string{ipv4ID, ipv6ID}).Return(&instance.Server{
					Name:     "machine",
					Hostname: "machine",
					ID:       serverID,
					Zone:     scw.ZoneFrPar1,
					State:    instance.ServerStateStopped,
					PublicIPs: []*instance.ServerIP{
						{Address: net.IPv4(42, 42, 42, 42)},
						{Address: net.IP{42, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 42}},
					},
				}, nil)
				i.CreatePrivateNIC(gomock.Any(), scw.ZoneFrPar1, serverID, privateNetworkID).Return(&instance.PrivateNIC{
					ID: privateNICID,
				}, nil)
				i.FindPrivateNICIPs(gomock.Any(), privateNICID).Return([]*ipam.IP{
					{Address: scw.IPNet{IPNet: net.IPNet{IP: net.IPv4(10, 0, 0, 1), Mask: net.CIDRMask(24, 32)}}},
				}, nil)

				// LB configuration
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar1, nil) // Get main LB zone.
				i.FindLB(gomock.Any(), scw.ZoneFrPar1, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
					ID:   lbID,
					Zone: scw.ZoneFrPar1,
				}, nil)
				i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
				i.ListBackends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Backend{
					{
						ID:   backendID,
						Name: servicelb.APIServerPortName,
					},
					{
						ID:   backendID2,
						Name: "port-9345",
					},
				}, nil)
				i.AddBackendServer(gomock.Any(), scw.ZoneFrPar1, backendID, "10.0.0.1")
				i.AddBackendServer(gomock.Any(), scw.ZoneFrPar1, backendID2, "10.0.0.1")
				i.ListFrontends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Frontend{
					{
						ID:   frontendID,
						Name: servicelb.APIServerPortName,
					},
					{
						ID:   frontendID2,
						Name: "port-9345",
					},
				}, nil)
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar1, frontendID, "machine").Return(nil, client.ErrNoItemFound)
				i.CreateLBACL(gomock.Any(), scw.ZoneFrPar1, frontendID, "machine", machineACLIndex, lb.ACLActionTypeAllow, []string{"42.42.42.42", "2a00::2a"})
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar1, frontendID2, "machine").Return(nil, client.ErrNoItemFound)
				i.CreateLBACL(gomock.Any(), scw.ZoneFrPar1, frontendID2, "machine", machineACLIndex, lb.ACLActionTypeAllow, []string{"42.42.42.42", "2a00::2a"})

				// Cloud Init
				i.GetAllServerUserData(gomock.Any(), scw.ZoneFrPar1, serverID).Return(map[string]io.Reader{}, nil)
				i.SetServerUserData(gomock.Any(), scw.ZoneFrPar1, serverID, cloudInitUserDataKey, cloudInitData)

				// Start
				i.ServerAction(gomock.Any(), scw.ZoneFrPar1, serverID, instance.ServerActionPoweron)
			},
			asserts: func(g *WithT, m *scope.Machine) {
				g.Expect(m.ScalewayMachine.Status.Addresses).To(Equal([]clusterv1.MachineAddress{
					{Type: clusterv1.MachineHostName, Address: "machine"},
					{Type: clusterv1.MachineExternalIP, Address: "42.42.42.42"},
					{Type: clusterv1.MachineExternalIP, Address: "2a00::2a"},
					{Type: clusterv1.MachineExternalDNS, Address: "11111111-1111-1111-1111-111111111111.pub.instances.scw.cloud"},
					{Type: clusterv1.MachineInternalIP, Address: "10.0.0.1"},
				}))
				g.Expect(m.ScalewayMachine.Spec.ProviderID).To(Equal("scaleway://instance/fr-par-1/11111111-1111-1111-1111-111111111111"))
			},
		},
		{
			name: "create machine with additional block, local and scratch volumes",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
						Spec: clusterv1.MachineSpec{
							FailureDomain: "fr-par-1",
							Bootstrap: clusterv1.Bootstrap{
								DataSecretName: new("bootstrap"),
							},
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
						Spec: infrav1.ScalewayMachineSpec{
							CommercialType: "DEV1-S",
							Image: infrav1.Image{
								IDOrName: infrav1.IDOrName{
									ID: imageID,
								},
							},
							RootVolume: infrav1.RootVolume{
								Type: "block",
								Size: 42,
							},
							AdditionalVolumes: []infrav1.AdditionalVolume{
								{Type: "block", Size: 20, IOPS: 5000},
								{Type: "local", Size: 10},
								{Type: "scratch", Size: 50},
							},
						},
					},
					Cluster: &scope.Cluster{
						ScalewayCluster: &infrav1.ScalewayCluster{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster",
								Namespace: "default",
							},
							Spec: infrav1.ScalewayClusterSpec{
								Network: infrav1.ScalewayClusterNetwork{
									PrivateNetwork: infrav1.PrivateNetworkSpec{
										Enabled: new(true),
									},
								},
							},
							Status: infrav1.ScalewayClusterStatus{
								Network: infrav1.ScalewayClusterNetworkStatus{
									PrivateNetworkID: privateNetworkID,
								},
							},
						},
					},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			objects: []runtime.Object{
				&corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "bootstrap",
						Namespace: "default",
					},
					Data: map[string][]byte{
						"value": []byte(cloudInitBootstrap),
					},
				},
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-1", infrav1.MachineTypeInstance).Return(scw.ZoneFrPar1, nil)
				i.FindServer(gomock.Any(), scw.ZoneFrPar1, tags).Return(nil, client.ErrNoItemFound)
				i.CreateServer(
					gomock.Any(),
					scw.ZoneFrPar1,
					"machine",
					"DEV1-S",
					imageID,
					nil,
					nil,
					42*scw.GB,
					instance.VolumeVolumeTypeSbsVolume,
					[]scw.Size{50 * scw.GB},
					tags,
				).Return(&instance.Server{
					Name:     "machine",
					Hostname: "machine",
					ID:       serverID,
					Zone:     scw.ZoneFrPar1,
					State:    instance.ServerStateStopped,
				}, nil)

				// Additional volumes: block (index 0), local (index 1), scratch (index 2, skipped).
				i.FindVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*block.Volume{}, nil)
				i.CreateVolume(gomock.Any(), scw.ZoneFrPar1, "machine-0", 20*scw.GB, int64(5000), tags).Return(&block.Volume{
					ID:   blockVolumeID,
					Name: "machine-0",
				}, nil)
				i.AttachServerVolume(gomock.Any(), scw.ZoneFrPar1, serverID, blockVolumeID, false)
				i.FindInstanceVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.Volume{}, nil)
				i.CreateInstanceVolume(gomock.Any(), scw.ZoneFrPar1, "machine-1", 10*scw.GB, tags).Return(&instance.Volume{
					ID:   localVolumeID,
					Name: "machine-1",
				}, nil)
				i.AttachServerVolume(gomock.Any(), scw.ZoneFrPar1, serverID, localVolumeID, true)

				// Private NIC (no public IPs).
				i.CreatePrivateNIC(gomock.Any(), scw.ZoneFrPar1, serverID, privateNetworkID).Return(&instance.PrivateNIC{
					ID: privateNICID,
				}, nil)
				i.FindPrivateNICIPs(gomock.Any(), privateNICID).Return([]*ipam.IP{
					{Address: scw.IPNet{IPNet: net.IPNet{IP: net.IPv4(10, 0, 0, 1), Mask: net.CIDRMask(24, 32)}}},
				}, nil)

				// LB: worker node, so no backend or ACL changes.
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar1, nil)
				i.FindLB(gomock.Any(), scw.ZoneFrPar1, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
					ID:   lbID,
					Zone: scw.ZoneFrPar1,
				}, nil)
				i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
				i.ListFrontends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Frontend{{ID: frontendID}}, nil)
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar1, frontendID, "machine").Return(nil, client.ErrNoItemFound)

				// Cloud Init
				i.GetAllServerUserData(gomock.Any(), scw.ZoneFrPar1, serverID).Return(map[string]io.Reader{}, nil)
				i.SetServerUserData(gomock.Any(), scw.ZoneFrPar1, serverID, cloudInitUserDataKey, cloudInitData)

				// Start
				i.ServerAction(gomock.Any(), scw.ZoneFrPar1, serverID, instance.ServerActionPoweron)
			},
			asserts: func(g *WithT, m *scope.Machine) {
				g.Expect(m.ScalewayMachine.Spec.ProviderID).To(Equal("scaleway://instance/fr-par-1/11111111-1111-1111-1111-111111111111"))
			},
		},
		{
			name: "node has joined cluster: need to clean userdata",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
							Labels:    map[string]string{clusterv1.MachineControlPlaneLabel: ""},
						},
						Spec: clusterv1.MachineSpec{
							FailureDomain: "fr-par-1",
							Bootstrap: clusterv1.Bootstrap{
								DataSecretName: new("bootstrap"),
							},
						},
						Status: clusterv1.MachineStatus{
							NodeRef: clusterv1.MachineNodeReference{
								Name: "cluster",
							},
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
						Spec: infrav1.ScalewayMachineSpec{
							CommercialType: "DEV1-S",
							Image: infrav1.Image{
								IDOrName: infrav1.IDOrName{
									ID: imageID,
								},
							},
							PublicNetwork: infrav1.PublicNetwork{
								EnableIPv4: new(true),
								EnableIPv6: new(true),
							},
							RootVolume: infrav1.RootVolume{
								Size: 42,
							},
							ProviderID: "scaleway://instance/fr-par-1/11111111-1111-1111-1111-111111111111",
						},
					},
					Cluster: &scope.Cluster{
						ScalewayCluster: &infrav1.ScalewayCluster{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster",
								Namespace: "default",
							},
							Spec: infrav1.ScalewayClusterSpec{
								Network: infrav1.ScalewayClusterNetwork{
									PrivateNetwork: infrav1.PrivateNetworkSpec{
										Enabled: new(true),
									},
								},
							},
							Status: infrav1.ScalewayClusterStatus{
								Network: infrav1.ScalewayClusterNetworkStatus{
									PrivateNetworkID: privateNetworkID,
								},
							},
						},
					},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			objects: []runtime.Object{},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-1", infrav1.MachineTypeInstance).Return(scw.ZoneFrPar1, nil)
				i.FindServer(gomock.Any(), scw.ZoneFrPar1, tags).Return(&instance.Server{
					Name:     "machine",
					Hostname: "machine",
					ID:       serverID,
					Zone:     scw.ZoneFrPar1,
					State:    instance.ServerStateStopped,
					PublicIPs: []*instance.ServerIP{
						{Address: net.IPv4(42, 42, 42, 42)},
						{Address: net.IP{42, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 42}},
					},
				}, nil)
				i.GetAllServerUserData(gomock.Any(), scw.ZoneFrPar1, serverID).Return(map[string]io.Reader{
					cloudInitUserDataKey: strings.NewReader(cloudInitData),
				}, nil)
				i.DeleteServerUserData(gomock.Any(), scw.ZoneFrPar1, serverID, cloudInitUserDataKey)
			},
			asserts: func(g *WithT, m *scope.Machine) {},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			scwMock := mock_client.NewMockInterface(mockCtrl)

			tt.expect(scwMock.EXPECT())

			s := &Service{
				Machine: tt.fields.Machine,
			}
			s.ScalewayClient = scwMock
			s.Client = fake.NewFakeClient(tt.objects...)
			if err := s.Reconcile(tt.args.ctx); (err != nil) != tt.wantErr {
				t.Errorf("Service.Reconcile() error = %v, wantErr %v", err, tt.wantErr)
			}
			tt.asserts(g, s.Machine)
		})
	}
}

func TestService_Delete(t *testing.T) {
	t.Parallel()
	type fields struct {
		Machine *scope.Machine
	}
	type args struct {
		ctx context.Context
	}
	tests := []struct {
		name    string
		fields  fields
		args    args
		wantErr bool
		expect  func(i *mock_client.MockInterfaceMockRecorder)
	}{
		{
			name: "invalid zone, do nothing",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						Spec: clusterv1.MachineSpec{
							FailureDomain: "invalidvalue",
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{},
					Cluster:         &scope.Cluster{},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				i.GetZoneOrDefaultForMachine("invalidvalue", infrav1.MachineTypeInstance).Return(scw.Zone(""), errors.New("invalid zone"))
			},
		},
		{
			name: "delete control-plane machine",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
							Labels:    map[string]string{clusterv1.MachineControlPlaneLabel: ""},
						},
						Spec: clusterv1.MachineSpec{
							FailureDomain: "fr-par-1",
							Bootstrap: clusterv1.Bootstrap{
								DataSecretName: new("bootstrap"),
							},
						},
						Status: clusterv1.MachineStatus{
							NodeRef: clusterv1.MachineNodeReference{
								Name: "cluster",
							},
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
						Spec: infrav1.ScalewayMachineSpec{
							CommercialType: "DEV1-S",
							Image: infrav1.Image{
								IDOrName: infrav1.IDOrName{
									ID: imageID,
								},
							},
							PublicNetwork: infrav1.PublicNetwork{
								EnableIPv4: new(true),
								EnableIPv6: new(true),
							},
							RootVolume: infrav1.RootVolume{
								Size: 42,
							},
							ProviderID: "scaleway://instance/fr-par-1/11111111-1111-1111-1111-111111111111",
						},
					},
					Cluster: &scope.Cluster{
						ScalewayCluster: &infrav1.ScalewayCluster{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster",
								Namespace: "default",
							},
							Spec: infrav1.ScalewayClusterSpec{
								Network: infrav1.ScalewayClusterNetwork{
									PrivateNetwork: infrav1.PrivateNetworkSpec{
										Enabled: new(true),
									},
								},
							},
							Status: infrav1.ScalewayClusterStatus{
								Network: infrav1.ScalewayClusterNetworkStatus{
									PrivateNetworkID: privateNetworkID,
								},
							},
						},
					},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-1", infrav1.MachineTypeInstance).Return(scw.ZoneFrPar1, nil)
				i.FindServer(gomock.Any(), scw.ZoneFrPar1, tags).Return(&instance.Server{
					Name:     "machine",
					Hostname: "machine",
					ID:       serverID,
					Zone:     scw.ZoneFrPar1,
					State:    instance.ServerStateStopped,
					PublicIPs: []*instance.ServerIP{
						{ID: ipv4ID, Address: net.IPv4(42, 42, 42, 42)},
						{ID: ipv6ID, Address: net.IP{42, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 42}},
					},
					PrivateNics: []*instance.PrivateNIC{
						{ID: privateNICID, PrivateNetworkID: privateNetworkID},
					},
					Volumes: map[string]*instance.VolumeServer{
						"0": {
							ID:         bootVolumeID,
							Boot:       true,
							VolumeType: instance.VolumeServerVolumeTypeLSSD,
						},
						"1": {
							ID:         extraVolumeID,
							VolumeType: instance.VolumeServerVolumeTypeLSSD,
						},
					},
				}, nil)

				// LB config
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar1, nil)
				i.FindLB(gomock.Any(), scw.ZoneFrPar1, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
					ID:   lbID,
					Zone: scw.ZoneFrPar1,
				}, nil)
				i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
				i.ListFrontends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Frontend{{
					ID:   frontendID,
					Name: servicelb.APIServerPortName,
				}}, nil)
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar1, frontendID, "machine").Return(&lb.ACL{
					ID:   lbACLID,
					Name: "machine",
				}, nil)
				i.DeleteLBACL(gomock.Any(), scw.ZoneFrPar1, lbACLID)
				i.FindPrivateNICIPs(gomock.Any(), privateNICID).Return([]*ipam.IP{
					{Address: scw.IPNet{IPNet: net.IPNet{IP: net.IPv4(10, 0, 0, 1), Mask: net.CIDRMask(24, 32)}}},
				}, nil)
				i.ListBackends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Backend{{
					ID:   backendID,
					Pool: []string{"10.0.0.1"},
				}}, nil)
				i.RemoveBackendServer(gomock.Any(), scw.ZoneFrPar1, backendID, "10.0.0.1")

				// Cleanup public IPs
				i.FindIPs(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.IP{{ID: ipv4ID}, {ID: ipv6ID}}, nil)
				i.DeleteIP(gomock.Any(), scw.ZoneFrPar1, ipv4ID)
				i.DeleteIP(gomock.Any(), scw.ZoneFrPar1, ipv6ID)

				// Volumes detach and remove
				i.UpdateInstanceVolumeTags(gomock.Any(), scw.ZoneFrPar1, bootVolumeID, tags)
				i.FindVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*block.Volume{
					{
						ID:     bootVolumeID,
						Status: block.VolumeStatusAvailable,
					},
				}, nil)
				i.DetachServerVolume(gomock.Any(), scw.ZoneFrPar1, serverID, bootVolumeID)
				i.DeleteVolume(gomock.Any(), scw.ZoneFrPar1, bootVolumeID)
				i.FindInstanceVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.Volume{}, nil)

				// Delete server
				i.DeleteServer(gomock.Any(), scw.ZoneFrPar1, serverID)
			},
		},
		{
			name: "delete control-plane machine without private nic",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
							Labels:    map[string]string{clusterv1.MachineControlPlaneLabel: ""},
						},
						Spec: clusterv1.MachineSpec{
							FailureDomain: "fr-par-1",
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
					},
					Cluster: &scope.Cluster{
						ScalewayCluster: &infrav1.ScalewayCluster{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster",
								Namespace: "default",
							},
							Spec: infrav1.ScalewayClusterSpec{
								Network: infrav1.ScalewayClusterNetwork{
									PrivateNetwork: infrav1.PrivateNetworkSpec{
										Enabled: new(true),
									},
								},
							},
							Status: infrav1.ScalewayClusterStatus{
								Network: infrav1.ScalewayClusterNetworkStatus{
									PrivateNetworkID: privateNetworkID,
								},
							},
						},
					},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-1", infrav1.MachineTypeInstance).Return(scw.ZoneFrPar1, nil)
				i.FindServer(gomock.Any(), scw.ZoneFrPar1, tags).Return(&instance.Server{
					Name:  "machine",
					ID:    serverID,
					Zone:  scw.ZoneFrPar1,
					State: instance.ServerStateStopped,
					PublicIPs: []*instance.ServerIP{
						{ID: ipv4ID, Address: net.IPv4(42, 42, 42, 42), Family: instance.ServerIPIPFamilyInet},
					},
					Volumes: map[string]*instance.VolumeServer{
						"0": {
							ID:         bootVolumeID,
							Boot:       true,
							VolumeType: instance.VolumeServerVolumeTypeLSSD,
						},
					},
				}, nil)

				// LB ACL cleanup. No private NIC: no NIC is created and no backend is removed.
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar1, nil)
				i.FindLB(gomock.Any(), scw.ZoneFrPar1, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
					ID:   lbID,
					Zone: scw.ZoneFrPar1,
				}, nil)
				i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
				i.ListFrontends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Frontend{{
					ID:   frontendID,
					Name: servicelb.APIServerPortName,
				}}, nil)
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar1, frontendID, "machine").Return(nil, client.ErrNoItemFound)

				// Cleanup public IPs
				i.FindIPs(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.IP{{ID: ipv4ID}}, nil)
				i.DeleteIP(gomock.Any(), scw.ZoneFrPar1, ipv4ID)

				// Volumes
				i.UpdateInstanceVolumeTags(gomock.Any(), scw.ZoneFrPar1, bootVolumeID, tags)
				i.FindVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*block.Volume{}, nil)
				i.FindInstanceVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.Volume{}, nil)

				// Delete server
				i.DeleteServer(gomock.Any(), scw.ZoneFrPar1, serverID)
			},
		},
		{
			name: "delete control-plane machine with private network ID missing in status",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
							Labels:    map[string]string{clusterv1.MachineControlPlaneLabel: ""},
						},
						Spec: clusterv1.MachineSpec{
							FailureDomain: "fr-par-1",
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
					},
					Cluster: &scope.Cluster{
						ScalewayCluster: &infrav1.ScalewayCluster{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster",
								Namespace: "default",
							},
							Spec: infrav1.ScalewayClusterSpec{
								Network: infrav1.ScalewayClusterNetwork{
									PrivateNetwork: infrav1.PrivateNetworkSpec{
										Enabled: new(true),
									},
								},
							},
						},
					},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-1", infrav1.MachineTypeInstance).Return(scw.ZoneFrPar1, nil)
				i.FindServer(gomock.Any(), scw.ZoneFrPar1, tags).Return(&instance.Server{
					Name:  "machine",
					ID:    serverID,
					Zone:  scw.ZoneFrPar1,
					State: instance.ServerStateStopped,
					PublicIPs: []*instance.ServerIP{
						{ID: ipv4ID, Address: net.IPv4(42, 42, 42, 42), Family: instance.ServerIPIPFamilyInet},
					},
					PrivateNics: []*instance.PrivateNIC{
						{ID: privateNICID, PrivateNetworkID: privateNetworkID},
					},
					Volumes: map[string]*instance.VolumeServer{
						"0": {
							ID:         bootVolumeID,
							Boot:       true,
							VolumeType: instance.VolumeServerVolumeTypeLSSD,
						},
					},
				}, nil)

				// LB ACL cleanup.
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar1, nil)
				i.FindLB(gomock.Any(), scw.ZoneFrPar1, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
					ID:   lbID,
					Zone: scw.ZoneFrPar1,
				}, nil)
				i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
				i.ListFrontends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Frontend{{
					ID:   frontendID,
					Name: servicelb.APIServerPortName,
				}}, nil)
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar1, frontendID, "machine").Return(nil, client.ErrNoItemFound)

				// Private network ID unknown: the private NIC of the server is
				// used, and its IP (not the public one) is removed from the backend.
				i.FindPrivateNICIPs(gomock.Any(), privateNICID).Return([]*ipam.IP{
					{Address: scw.IPNet{IPNet: net.IPNet{IP: net.IPv4(10, 0, 0, 1), Mask: net.CIDRMask(24, 32)}}},
				}, nil)
				i.ListBackends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Backend{{
					ID:   backendID,
					Pool: []string{"10.0.0.1", "42.42.42.42"},
				}}, nil)
				i.RemoveBackendServer(gomock.Any(), scw.ZoneFrPar1, backendID, "10.0.0.1")

				// Cleanup public IPs
				i.FindIPs(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.IP{{ID: ipv4ID}}, nil)
				i.DeleteIP(gomock.Any(), scw.ZoneFrPar1, ipv4ID)

				// Volumes
				i.UpdateInstanceVolumeTags(gomock.Any(), scw.ZoneFrPar1, bootVolumeID, tags)
				i.FindVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*block.Volume{}, nil)
				i.FindInstanceVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.Volume{}, nil)

				// Delete server
				i.DeleteServer(gomock.Any(), scw.ZoneFrPar1, serverID)
			},
		},
		{
			name: "delete control-plane machine with private nic without IP",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
							Labels:    map[string]string{clusterv1.MachineControlPlaneLabel: ""},
						},
						Spec: clusterv1.MachineSpec{
							FailureDomain: "fr-par-1",
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
					},
					Cluster: &scope.Cluster{
						ScalewayCluster: &infrav1.ScalewayCluster{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster",
								Namespace: "default",
							},
							Spec: infrav1.ScalewayClusterSpec{
								Network: infrav1.ScalewayClusterNetwork{
									PrivateNetwork: infrav1.PrivateNetworkSpec{
										Enabled: new(true),
									},
								},
							},
							Status: infrav1.ScalewayClusterStatus{
								Network: infrav1.ScalewayClusterNetworkStatus{
									PrivateNetworkID: privateNetworkID,
								},
							},
						},
					},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-1", infrav1.MachineTypeInstance).Return(scw.ZoneFrPar1, nil)
				i.FindServer(gomock.Any(), scw.ZoneFrPar1, tags).Return(&instance.Server{
					Name:  "machine",
					ID:    serverID,
					Zone:  scw.ZoneFrPar1,
					State: instance.ServerStateStopped,
					PublicIPs: []*instance.ServerIP{
						{ID: ipv4ID, Address: net.IPv4(42, 42, 42, 42), Family: instance.ServerIPIPFamilyInet},
					},
					PrivateNics: []*instance.PrivateNIC{
						{ID: privateNICID, PrivateNetworkID: privateNetworkID},
					},
					Volumes: map[string]*instance.VolumeServer{
						"0": {
							ID:         bootVolumeID,
							Boot:       true,
							VolumeType: instance.VolumeServerVolumeTypeLSSD,
						},
					},
				}, nil)

				// LB ACL cleanup.
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar1, nil)
				i.FindLB(gomock.Any(), scw.ZoneFrPar1, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
					ID:   lbID,
					Zone: scw.ZoneFrPar1,
				}, nil)
				i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
				i.ListFrontends(gomock.Any(), scw.ZoneFrPar1, lbID).Return([]*lb.Frontend{{
					ID:   frontendID,
					Name: servicelb.APIServerPortName,
				}}, nil)
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar1, frontendID, "machine").Return(nil, client.ErrNoItemFound)

				// No IP in IPAM for the private NIC: Delete does not wait for
				// one and no backend is removed.
				i.FindPrivateNICIPs(gomock.Any(), privateNICID).Return(nil, nil)

				// Cleanup public IPs
				i.FindIPs(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.IP{{ID: ipv4ID}}, nil)
				i.DeleteIP(gomock.Any(), scw.ZoneFrPar1, ipv4ID)

				// Volumes
				i.UpdateInstanceVolumeTags(gomock.Any(), scw.ZoneFrPar1, bootVolumeID, tags)
				i.FindVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*block.Volume{}, nil)
				i.FindInstanceVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.Volume{}, nil)

				// Delete server
				i.DeleteServer(gomock.Any(), scw.ZoneFrPar1, serverID)
			},
		},
		{
			name: "delete machine with additional block and local volumes",
			fields: fields{
				Machine: &scope.Machine{
					Machine: &clusterv1.Machine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
						Spec: clusterv1.MachineSpec{
							FailureDomain: "fr-par-1",
						},
					},
					ScalewayMachine: &infrav1.ScalewayMachine{
						ObjectMeta: metav1.ObjectMeta{
							Name:      "machine",
							Namespace: "default",
						},
						Spec: infrav1.ScalewayMachineSpec{
							CommercialType: "DEV1-S",
							Image: infrav1.Image{
								IDOrName: infrav1.IDOrName{
									ID: imageID,
								},
							},
							RootVolume: infrav1.RootVolume{
								Type: "local",
								Size: 42,
							},
							AdditionalVolumes: []infrav1.AdditionalVolume{
								{Type: "block", Size: 20, IOPS: 5000},
								{Type: "local", Size: 10},
							},
							ProviderID: "scaleway://instance/fr-par-1/11111111-1111-1111-1111-111111111111",
						},
					},
					Cluster: &scope.Cluster{
						ScalewayCluster: &infrav1.ScalewayCluster{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster",
								Namespace: "default",
							},
						},
					},
				},
			},
			args: args{
				ctx: context.TODO(),
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-1", infrav1.MachineTypeInstance).Return(scw.ZoneFrPar1, nil)
				i.FindServer(gomock.Any(), scw.ZoneFrPar1, tags).Return(&instance.Server{
					Name:  "machine",
					ID:    serverID,
					Zone:  scw.ZoneFrPar1,
					State: instance.ServerStateStopped,
					Volumes: map[string]*instance.VolumeServer{
						"0": {
							ID:         bootVolumeID,
							Boot:       true,
							VolumeType: instance.VolumeServerVolumeTypeLSSD,
						},
						"1": {
							ID:         blockVolumeID,
							VolumeType: instance.VolumeServerVolumeTypeSbsVolume,
						},
						"2": {
							ID:         localVolumeID,
							VolumeType: instance.VolumeServerVolumeTypeLSSD,
						},
					},
				}, nil)

				// No LB found (filtered).
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar1, nil)
				i.FindLB(gomock.Any(), scw.ZoneFrPar1, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(nil, client.ErrNoItemFound)

				// No public IPs to clean up.
				i.FindIPs(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.IP{}, nil)

				// Volumes detach and remove.
				i.UpdateInstanceVolumeTags(gomock.Any(), scw.ZoneFrPar1, bootVolumeID, tags)
				i.FindVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*block.Volume{
					{
						ID:     blockVolumeID,
						Status: block.VolumeStatusAvailable,
					},
				}, nil)
				i.DetachServerVolume(gomock.Any(), scw.ZoneFrPar1, serverID, blockVolumeID)
				i.DeleteVolume(gomock.Any(), scw.ZoneFrPar1, blockVolumeID)
				i.FindInstanceVolumes(gomock.Any(), scw.ZoneFrPar1, tags).Return([]*instance.Volume{
					{
						ID:    bootVolumeID,
						State: instance.VolumeStateAvailable,
					},
					{
						ID:    localVolumeID,
						State: instance.VolumeStateAvailable,
					},
				}, nil)
				i.DetachServerVolume(gomock.Any(), scw.ZoneFrPar1, serverID, bootVolumeID)
				i.DeleteInstanceVolume(gomock.Any(), scw.ZoneFrPar1, bootVolumeID)
				i.DetachServerVolume(gomock.Any(), scw.ZoneFrPar1, serverID, localVolumeID)
				i.DeleteInstanceVolume(gomock.Any(), scw.ZoneFrPar1, localVolumeID)

				// Delete server.
				i.DeleteServer(gomock.Any(), scw.ZoneFrPar1, serverID)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockCtrl := gomock.NewController(t)
			defer mockCtrl.Finish()

			scwMock := mock_client.NewMockInterface(mockCtrl)

			tt.expect(scwMock.EXPECT())

			s := &Service{
				Machine: tt.fields.Machine,
			}
			s.ScalewayClient = scwMock
			if err := s.Delete(tt.args.ctx); (err != nil) != tt.wantErr {
				t.Errorf("Service.Delete() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
