package metal

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"

	. "github.com/onsi/gomega"

	baremetal "github.com/scaleway/scaleway-sdk-go/api/baremetal/v1"
	baremetalv3 "github.com/scaleway/scaleway-sdk-go/api/baremetal/v3"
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
	serverID     = "11111111-1111-1111-1111-111111111111"
	offerID      = "22222222-2222-2222-2222-222222222222"
	osID         = "33333333-3333-3333-3333-333333333333"
	pnOptionID   = "44444444-4444-4444-4444-444444444444"
	privateNetID = "55555555-5555-5555-5555-555555555555"
	privateNICID = "66666666-6666-6666-6666-666666666666"
	lbID         = "77777777-7777-7777-7777-777777777777"
	frontendID   = "88888888-8888-8888-8888-888888888888"
	backendID    = "99999999-9999-9999-9999-999999999999"
	sshKeyID     = "aaaaaaa1-1111-1111-1111-111111111111"

	// bootstrapCloudConfig is CABPK-style bootstrap data: a Jinja-templated
	// cloud-config referencing the cloud-init datasource.
	bootstrapCloudConfig = `## template: jinja
#cloud-config
write_files:
- path: /run/kubeadm/kubeadm-join-config.yaml
  content: |
    name: '{{ ds.meta_data.hostname }}'
    provider-id: scaleway://baremetal/{{ ds.meta_data.zone }}/{{ ds.meta_data.id }}
runcmd:
- kubeadm join --config /run/kubeadm/kubeadm-join-config.yaml
`
)

// newMachineScope returns a machine scope for an Elastic Metal machine, along
// with the fake client objects to create.
func newMachineScope(controlPlane bool) (*scope.Machine, []runtime.Object) {
	machine := &clusterv1.Machine{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "machine",
			Namespace: "default",
		},
		Spec: clusterv1.MachineSpec{
			FailureDomain: "fr-par-2",
			Version:       "v1.31.2",
			Bootstrap: clusterv1.Bootstrap{
				DataSecretName: new("bootstrap"),
			},
		},
	}

	if controlPlane {
		machine.Labels = map[string]string{clusterv1.MachineControlPlaneLabel: ""}
	}

	objects := []runtime.Object{
		&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "bootstrap",
				Namespace: "default",
			},
			Data: map[string][]byte{
				"value": []byte(bootstrapCloudConfig),
			},
		},
	}

	return &scope.Machine{
		Machine: machine,
		ScalewayMachine: &infrav1.ScalewayMachine{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "machine",
				Namespace: "default",
			},
			Spec: infrav1.ScalewayMachineSpec{
				Type:           infrav1.MachineTypeElasticMetal,
				CommercialType: "EM-A116X-SSD",
				ElasticMetal: infrav1.ElasticMetalSpec{
					OS: infrav1.ElasticMetalOS{
						Name:    "Ubuntu",
						Version: "24.04",
					},
					SSHKeyIDs:    []infrav1.UUID{sshKeyID},
					Provisioning: &defaultedProvisioning,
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
						PrivateNetworkID: privateNetID,
					},
				},
			},
		},
	}, objects
}

func TestService_Reconcile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		machine func() (*scope.Machine, []runtime.Object)
		wantErr bool
		expect  func(i *mock_client.MockInterfaceMockRecorder)
		asserts func(g *WithT, m *scope.Machine)
	}{
		{
			// The server is created without an OS installation: the OS is
			// installed once the server is delivered, with its user data.
			name: "create machine: server is being delivered",
			machine: func() (*scope.Machine, []runtime.Object) {
				return newMachineScope(false)
			},
			wantErr: true,
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(nil, client.ErrNoItemFound)
				i.FindOffer(gomock.Any(), scw.ZoneFrPar2, "EM-A116X-SSD", baremetal.OfferSubscriptionPeriodHourly).Return(newOffer(false), nil)
				i.FindOS(gomock.Any(), scw.ZoneFrPar2, offerID, "Ubuntu", "24.04").Return(newOS(), nil)
				i.CreateMetalServer(
					gomock.Any(),
					scw.ZoneFrPar2,
					"machine",
					offerID,
					[]string{pnOptionID},
					tags,
				).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusDelivering,
				}, nil)
				// Nothing else is done until the server is delivered.
			},
		},
		{
			name: "create machine with monthly billing",
			machine: func() (*scope.Machine, []runtime.Object) {
				m, objects := newMachineScope(false)
				m.ScalewayMachine.Spec.ElasticMetal.Billing = infrav1.BillingModeMonthly

				return m, objects
			},
			wantErr: true, // The created server is delivering.
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(nil, client.ErrNoItemFound)
				i.FindOffer(gomock.Any(), scw.ZoneFrPar2, "EM-A116X-SSD", baremetal.OfferSubscriptionPeriodMonthly).Return(newOffer(true), nil)
				i.FindOS(gomock.Any(), scw.ZoneFrPar2, offerID, "Ubuntu", "24.04").Return(newOS(), nil)
				i.CreateMetalServer(
					gomock.Any(),
					scw.ZoneFrPar2,
					"machine",
					offerID,
					nil, // The private network option is enabled by default.
					tags,
				).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusDelivering,
				}, nil)
			},
		},
		{
			// The user data is validated before the server is ordered: no
			// server is created when the bootstrap data is not supported.
			name: "create machine: invalid bootstrap data",
			machine: func() (*scope.Machine, []runtime.Object) {
				m, objects := newMachineScope(false)
				objects[0].(*corev1.Secret).Data["value"] = []byte("#!/bin/bash\necho bootstrap\n")

				return m, objects
			},
			wantErr: true,
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(nil, client.ErrNoItemFound)
				i.FindOffer(gomock.Any(), scw.ZoneFrPar2, "EM-A116X-SSD", baremetal.OfferSubscriptionPeriodHourly).Return(newOffer(false), nil)
				i.FindOS(gomock.Any(), scw.ZoneFrPar2, offerID, "Ubuntu", "24.04").Return(newOS(), nil)
				// CreateMetalServer must not be called.
			},
		},
		{
			// No server is created when the user data does not fit in the
			// Elastic Metal user data size limit.
			name: "create machine: user data too large",
			machine: func() (*scope.Machine, []runtime.Object) {
				m, objects := newMachineScope(false)
				objects[0].(*corev1.Secret).Data["value"] = []byte("#cloud-config\nwrite_files:\n- path: /etc/big\n  content: " +
					base64.StdEncoding.EncodeToString(randomBytes(12*1024)) + "\n")

				return m, objects
			},
			wantErr: true,
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(nil, client.ErrNoItemFound)
				i.FindOffer(gomock.Any(), scw.ZoneFrPar2, "EM-A116X-SSD", baremetal.OfferSubscriptionPeriodHourly).Return(newOffer(false), nil)
				i.FindOS(gomock.Any(), scw.ZoneFrPar2, offerID, "Ubuntu", "24.04").Return(newOS(), nil)
				// CreateMetalServer must not be called.
			},
		},
		{
			// The Private Network option is enabled before the server is
			// attached to the Private Network.
			name: "delivered server: enable Private Network option first",
			machine: func() (*scope.Machine, []runtime.Object) {
				return newMachineScope(false)
			},
			wantErr: true, // The option is being enabled.
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
				}, nil)
				i.ListServerPrivateNetworks(gomock.Any(), scw.ZoneFrPar2, serverID).Return(nil, nil)
				i.FindOffer(gomock.Any(), scw.ZoneFrPar2, "EM-A116X-SSD", baremetal.OfferSubscriptionPeriodHourly).Return(newOffer(false), nil)
				i.InstallMetalServerOption(gomock.Any(), scw.ZoneFrPar2, serverID, pnOptionID).Return(&baremetal.Server{}, nil)
				// No AddServerPrivateNetwork, no InstallMetalServer.
			},
		},
		{
			name: "delivered server: install OS with user data",
			machine: func() (*scope.Machine, []runtime.Object) {
				return newMachineScope(false)
			},
			wantErr: true, // The OS installation is in progress.
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
					Options: []*baremetal.ServerOption{{
						ID:             pnOptionID,
						Status:         baremetal.ServerOptionOptionStatusOptionStatusEnable,
						PrivateNetwork: &baremetal.PrivateNetworkOption{},
					}},
				}, nil)

				// The server is attached to the cluster Private Network
				// before the user data is composed: the user data configures
				// the Private Network VLAN interface of the server.
				i.ListServerPrivateNetworks(gomock.Any(), scw.ZoneFrPar2, serverID).Return(nil, nil)
				i.AddServerPrivateNetwork(gomock.Any(), scw.ZoneFrPar2, serverID, privateNetID).Return(&baremetalv3.ServerPrivateNetwork{
					ID:               privateNICID,
					PrivateNetworkID: privateNetID,
					Vlan:             scw.Uint32Ptr(42),
				}, nil)

				i.FindOffer(gomock.Any(), scw.ZoneFrPar2, "EM-A116X-SSD", baremetal.OfferSubscriptionPeriodHourly).Return(newOffer(false), nil)
				i.FindOS(gomock.Any(), scw.ZoneFrPar2, offerID, "Ubuntu", "24.04").Return(newOS(), nil)

				// The user data (provisioning, rendered bootstrap data and Private Network VLAN)
				// is set before the OS installation, which consumes it.
				gomock.InOrder(
					i.UpdateMetalServerUserData(gomock.Any(), scw.ZoneFrPar2, serverID, gomock.Any()).DoAndReturn(
						func(_ context.Context, _ scw.Zone, _ string, userData []byte) error {
							decoded, err := decodedUserData(userData)
							if err != nil {
								return err
							}

							if !containsAll(decoded,
								"elastic-metal-node.yml",
								"https://github.com/kubernetes-sigs/image-builder/archive/refs/tags/v0.1.55.tar.gz",
								"kubernetes_deb_version: 1.31.2-*",
								"packer_builder_type: \"\"",
								"kubeadm join",
								"scaleway://baremetal/fr-par-2/"+serverID,
								"name: 'machine'",
								"grep -q -- --node-ip= /etc/default/kubelet || exit 1",
								"pn_vlan_id: 42",
								"51-private-network.yaml",
								"'dhcp4': true",
								"kubelet_extra_args: \"--node-ip=",
							) || strings.Contains(decoded, "ds.meta_data") {
								return client.ErrTooManyItemsFound // unexpected user data
							}

							return nil
						}),
					i.InstallMetalServer(gomock.Any(), scw.ZoneFrPar2, serverID, osID, "machine", []string{sshKeyID}).Return(&baremetal.Server{}, nil),
				)
			},
		},
		{
			// The OS must not be installed before the VLAN ID of the Private
			// Network attachment is known, as the user data configures it.
			name: "delivered server: Private Network attachment has no VLAN ID yet",
			machine: func() (*scope.Machine, []runtime.Object) {
				return newMachineScope(false)
			},
			wantErr: true,
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
				}, nil)
				i.ListServerPrivateNetworks(gomock.Any(), scw.ZoneFrPar2, serverID).Return([]*baremetalv3.ServerPrivateNetwork{
					{
						ID:               privateNICID,
						PrivateNetworkID: privateNetID,
						Status:           baremetalv3.ServerPrivateNetworkStatusAttaching,
					},
				}, nil)
				// No UpdateMetalServerUserData, no InstallMetalServer.
			},
		},
		{
			name: "OS is being installed",
			machine: func() (*scope.Machine, []runtime.Object) {
				return newMachineScope(false)
			},
			wantErr: true,
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
					Install: &baremetal.ServerInstall{
						OsID:   osID,
						Status: baremetal.ServerInstallStatusInstalling,
					},
				}, nil)
				// The OS is not installed again.
			},
		},
		{
			name: "OS installation failed",
			machine: func() (*scope.Machine, []runtime.Object) {
				return newMachineScope(false)
			},
			wantErr: true,
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
					Install: &baremetal.ServerInstall{
						OsID:   osID,
						Status: baremetal.ServerInstallStatusError,
					},
				}, nil)
			},
			asserts: func(g *WithT, m *scope.Machine) {
				g.Expect(m.ScalewayMachine.Status.Conditions).To(ContainElement(And(
					HaveField("Type", infrav1.ScalewayMachineElasticMetalReadyCondition),
					HaveField("Message", ContainSubstring("OS installation of Elastic Metal server "+serverID+" failed")),
				)))
			},
		},
		{
			name: "reconcile ready control-plane machine",
			machine: func() (*scope.Machine, []runtime.Object) {
				return newMachineScope(true)
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
					Install: &baremetal.ServerInstall{
						OsID:   osID,
						Status: baremetal.ServerInstallStatusCompleted,
					},
					IPs: []*baremetal.IP{
						{
							ID:      "1",
							Address: net.IPv4(42, 42, 42, 42),
							Version: baremetal.IPVersionIPv4,
						},
					},
				}, nil)

				// The OS is installed: the server Private Network attachment
				// is only listed to fetch its private IP.
				i.ListServerPrivateNetworks(gomock.Any(), scw.ZoneFrPar2, serverID).Return([]*baremetalv3.ServerPrivateNetwork{
					{
						ID:               privateNICID,
						PrivateNetworkID: privateNetID,
						Vlan:             scw.Uint32Ptr(42),
						Status:           baremetalv3.ServerPrivateNetworkStatusAttached,
					},
				}, nil)

				i.FindBaremetalPrivateNICIPs(gomock.Any(), privateNICID).Return([]*ipam.IP{
					{Address: scw.IPNet{IPNet: net.IPNet{IP: net.IPv4(10, 0, 0, 1), Mask: net.CIDRMask(24, 32)}}},
				}, nil)

				// LB configuration
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar2, nil) // Get main LB zone.
				i.FindLB(gomock.Any(), scw.ZoneFrPar2, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
					ID:   lbID,
					Zone: scw.ZoneFrPar2,
				}, nil)
				i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
				i.ListBackends(gomock.Any(), scw.ZoneFrPar2, lbID).Return([]*lb.Backend{
					{ID: backendID, Name: servicelb.APIServerPortName},
				}, nil)
				i.AddBackendServer(gomock.Any(), scw.ZoneFrPar2, backendID, "10.0.0.1")
				i.ListFrontends(gomock.Any(), scw.ZoneFrPar2, lbID).Return([]*lb.Frontend{
					{ID: frontendID, Name: servicelb.APIServerPortName},
				}, nil)
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar2, frontendID, "machine").Return(nil, client.ErrNoItemFound)
				i.CreateLBACL(gomock.Any(), scw.ZoneFrPar2, frontendID, "machine", machineACLIndex, lb.ACLActionTypeAllow, []string{"42.42.42.42"})
			},
			asserts: func(g *WithT, m *scope.Machine) {
				g.Expect(m.ScalewayMachine.Spec.ProviderID).To(Equal("scaleway://baremetal/fr-par-2/11111111-1111-1111-1111-111111111111"))
				g.Expect(m.ScalewayMachine.Status.Addresses).To(Equal([]clusterv1.MachineAddress{
					{Type: clusterv1.MachineHostName, Address: "machine"},
					{Type: clusterv1.MachineExternalIP, Address: "42.42.42.42"},
					{Type: clusterv1.MachineExternalDNS, Address: "11111111-1111-1111-1111-111111111111.pub.baremetal.scw.cloud"},
					{Type: clusterv1.MachineInternalIP, Address: "10.0.0.1"},
				}))
			},
		},
		{
			name: "unsupported OS",
			machine: func() (*scope.Machine, []runtime.Object) {
				m, objects := newMachineScope(false)
				m.ScalewayMachine.Spec.ElasticMetal.OS = infrav1.ElasticMetalOS{
					ID: infrav1.UUID(osID),
				}

				return m, objects
			},
			wantErr: true,
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(nil, client.ErrNoItemFound)
				i.FindOffer(gomock.Any(), scw.ZoneFrPar2, "EM-A116X-SSD", baremetal.OfferSubscriptionPeriodHourly).Return(&baremetal.Offer{
					ID:     offerID,
					Name:   "EM-A116X-SSD",
					Enable: true,
				}, nil)
				i.GetOS(gomock.Any(), scw.ZoneFrPar2, osID).Return(&baremetal.OS{
					ID:                 osID,
					Name:               "Windows",
					Version:            "2022",
					CloudInitSupported: true,
				}, nil)
				// findOS rejects the OS before the server is created.
			},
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

			m, objects := tt.machine()

			s := &Service{
				Machine: m,
			}
			s.ScalewayClient = scwMock
			s.Client = fake.NewFakeClient(objects...)

			err := s.Reconcile(context.TODO())
			if tt.wantErr {
				g.Expect(err).To(HaveOccurred())
			} else {
				g.Expect(err).ToNot(HaveOccurred())
			}

			if tt.asserts != nil {
				tt.asserts(g, m)
			}
		})
	}
}

func TestService_Delete(t *testing.T) {
	t.Parallel()

	// expectLBACL expects the lookup of the machine ACL on the control-plane
	// LB, which has no ACL for the machine.
	expectLBACL := func(i *mock_client.MockInterfaceMockRecorder, clusterTags []string) {
		i.GetZoneOrDefault("").Return(scw.ZoneFrPar2, nil) // Get main LB zone.
		i.FindLB(gomock.Any(), scw.ZoneFrPar2, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
			ID:   lbID,
			Zone: scw.ZoneFrPar2,
		}, nil)
		i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
		i.ListFrontends(gomock.Any(), scw.ZoneFrPar2, lbID).Return([]*lb.Frontend{
			{ID: frontendID, Name: servicelb.APIServerPortName},
		}, nil)
		i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar2, frontendID, "machine").Return(nil, client.ErrNoItemFound)
	}

	tests := []struct {
		name    string
		machine func() *scope.Machine
		wantErr bool
		expect  func(i *mock_client.MockInterfaceMockRecorder)
	}{
		{
			name: "delete machine",
			machine: func() *scope.Machine {
				m, _ := newMachineScope(false)
				return m
			},
			wantErr: true, // Deletion is asynchronous, a transient error is returned.
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
				}, nil)

				// LB configuration
				i.GetZoneOrDefault("").Return(scw.ZoneFrPar2, nil) // Get main LB zone.
				i.FindLB(gomock.Any(), scw.ZoneFrPar2, slices.Concat(clusterTags, []string{servicelb.CAPSMainLBTag})).Return(&lb.LB{
					ID:   lbID,
					Zone: scw.ZoneFrPar2,
				}, nil)
				i.FindLBs(gomock.Any(), slices.Concat(clusterTags, []string{servicelb.CAPSExtraLBTag})).Return(nil, nil)
				i.ListFrontends(gomock.Any(), scw.ZoneFrPar2, lbID).Return([]*lb.Frontend{
					{ID: frontendID, Name: servicelb.APIServerPortName},
				}, nil)
				i.FindLBACLByName(gomock.Any(), scw.ZoneFrPar2, frontendID, "machine").Return(nil, client.ErrNoItemFound)

				i.DeleteMetalServer(gomock.Any(), scw.ZoneFrPar2, serverID).Return(nil)
			},
		},
		{
			// The server is still being deleted: the deletion must not be
			// requested again, and the finalizer must be kept.
			name: "server is being deleted",
			machine: func() *scope.Machine {
				m, _ := newMachineScope(false)
				return m
			},
			wantErr: true, // Requeue until the server is gone.
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusDeleting,
				}, nil)
				expectLBACL(i, clusterTags)
				// No DeleteMetalServer.
			},
		},
		{
			// The zone is not served by Elastic Metal: nothing could have
			// been ordered, the deletion completes.
			name: "zone not served by Elastic Metal",
			machine: func() *scope.Machine {
				m, _ := newMachineScope(false)
				return m
			},
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				tags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster", "caps-scalewaymachine=machine"}

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(nil, fmt.Errorf("wrapped: %w", client.ErrZoneNotServed))
			},
		},
		{
			// No Private Network ID in the ScalewayCluster status (e.g. after a clusterctl move) and no
			// attachment IP: the LB backends removal is skipped and the server is deleted.
			name: "delete control-plane machine without private IP",
			machine: func() *scope.Machine {
				m, _ := newMachineScope(true)
				m.ScalewayCluster.Status.Network.PrivateNetworkID = ""
				return m
			},
			wantErr: true, // Deletion is asynchronous, a transient error is returned.
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
				}, nil)
				expectLBACL(i, clusterTags)

				i.ListServerPrivateNetworks(gomock.Any(), scw.ZoneFrPar2, serverID).Return([]*baremetalv3.ServerPrivateNetwork{
					{ID: privateNICID, PrivateNetworkID: privateNetID},
				}, nil)
				i.FindBaremetalPrivateNICIPs(gomock.Any(), privateNICID).Return(nil, nil)
				// No ListBackends, no RemoveBackendServer.

				i.DeleteMetalServer(gomock.Any(), scw.ZoneFrPar2, serverID).Return(nil)
			},
		},
		{
			name: "delete control-plane machine: remove private IP from LB backends",
			machine: func() *scope.Machine {
				m, _ := newMachineScope(true)
				return m
			},
			wantErr: true, // Deletion is asynchronous, a transient error is returned.
			expect: func(i *mock_client.MockInterfaceMockRecorder) {
				clusterTags := []string{"caps-namespace=default", "caps-scalewaycluster=cluster"}
				tags := slices.Concat(clusterTags, []string{"caps-scalewaymachine=machine"})

				i.GetZoneOrDefaultForMachine("fr-par-2", infrav1.MachineTypeElasticMetal).Return(scw.ZoneFrPar2, nil)
				i.FindMetalServer(gomock.Any(), scw.ZoneFrPar2, tags).Return(&baremetal.Server{
					ID:     serverID,
					Name:   "machine",
					Zone:   scw.ZoneFrPar2,
					Status: baremetal.ServerStatusReady,
				}, nil)
				expectLBACL(i, clusterTags)

				i.ListServerPrivateNetworks(gomock.Any(), scw.ZoneFrPar2, serverID).Return([]*baremetalv3.ServerPrivateNetwork{
					{ID: privateNICID, PrivateNetworkID: privateNetID},
				}, nil)
				i.FindBaremetalPrivateNICIPs(gomock.Any(), privateNICID).Return([]*ipam.IP{
					{Address: scw.IPNet{IPNet: net.IPNet{IP: net.IPv4(10, 0, 0, 1), Mask: net.CIDRMask(24, 32)}}},
				}, nil)
				i.ListBackends(gomock.Any(), scw.ZoneFrPar2, lbID).Return([]*lb.Backend{
					{ID: backendID, Name: servicelb.APIServerPortName, Pool: []string{"10.0.0.1"}},
				}, nil)
				i.RemoveBackendServer(gomock.Any(), scw.ZoneFrPar2, backendID, "10.0.0.1").Return(nil)

				i.DeleteMetalServer(gomock.Any(), scw.ZoneFrPar2, serverID).Return(nil)
			},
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

			m := tt.machine()

			s := &Service{
				Machine: m,
			}
			s.ScalewayClient = scwMock
			s.Client = fake.NewFakeClient()

			err := s.Delete(context.TODO())
			if tt.wantErr {
				g.Expect(err).To(HaveOccurred())
			} else {
				g.Expect(err).ToNot(HaveOccurred())
			}
		})
	}
}

func newOffer(pnOptionEnabled bool) *baremetal.Offer {
	return &baremetal.Offer{
		ID:     offerID,
		Name:   "EM-A116X-SSD",
		Enable: true,
		Options: []*baremetal.OfferOptionOffer{
			{
				ID:      pnOptionID,
				Type:    baremetal.OptionTypePrivateNetwork,
				Enabled: pnOptionEnabled,
			},
		},
	}
}

func newOS() *baremetal.OS {
	return &baremetal.OS{
		ID:                 osID,
		Name:               "Ubuntu",
		Version:            "24.04",
		CloudInitSupported: true,
	}
}

func containsAll(s string, substrings ...string) bool {
	for _, substr := range substrings {
		if !strings.Contains(s, substr) {
			return false
		}
	}

	return true
}
