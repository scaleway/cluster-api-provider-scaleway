// Package metal implements the Scaleway service reconciler for Elastic Metal
// servers.
package metal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/scaleway/scaleway-sdk-go/api/baremetal/v1"
	baremetalv3 "github.com/scaleway/scaleway-sdk-go/api/baremetal/v3"
	"github.com/scaleway/scaleway-sdk-go/api/ipam/v1"
	"github.com/scaleway/scaleway-sdk-go/api/lb/v1"
	"github.com/scaleway/scaleway-sdk-go/scw"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	utilerrors "k8s.io/apimachinery/pkg/util/errors"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/conditions"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/scope"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/client"
	servicelb "github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/lb"
	lbutil "github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/lb/util"
)

const (
	defaultBilling               = infrav1.BillingModeHourly
	elasticMetalProviderIDPrefix = "scaleway://baremetal"

	// machineACLIndex is the index of the ACL to use for the machine.
	machineACLIndex = int32(1)
)

var billingToSubscriptionPeriod = map[infrav1.BillingMode]baremetal.OfferSubscriptionPeriod{
	infrav1.BillingModeHourly:  baremetal.OfferSubscriptionPeriodHourly,
	infrav1.BillingModeMonthly: baremetal.OfferSubscriptionPeriodMonthly,
}

type Service struct {
	*scope.Machine
}

func New(machineScope *scope.Machine) *Service {
	return &Service{Machine: machineScope}
}

func (s *Service) Name() string {
	return "elastic-metal"
}

// billing returns the billing mode of the machine, defaulting to hourly.
func (s *Service) billing() infrav1.BillingMode {
	if billing := s.ScalewayMachine.Spec.ElasticMetal.Billing; billing != "" {
		return billing
	}

	return defaultBilling
}

// Reconcile reconciles the Elastic Metal server of the ScalewayMachine.
func (s *Service) Reconcile(ctx context.Context) (retErr error) {
	defer func() {
		condition := metav1.Condition{
			Type: infrav1.ScalewayMachineElasticMetalReadyCondition,
		}
		if retErr != nil {
			condition.Status = metav1.ConditionFalse
			condition.Reason = infrav1.ScalewayMachineElasticMetalReconciliationFailedReason
			condition.Message = retErr.Error()
		} else {
			condition.Status = metav1.ConditionTrue
			condition.Reason = infrav1.ScalewayMachineElasticMetalReadyReason
		}
		conditions.Set(s.ScalewayMachine, condition)
	}()

	server, err := s.ensureServer(ctx)
	if err != nil {
		return fmt.Errorf("failed to ensure server: %w", err)
	}

	if s.HasJoinedCluster() {
		return nil
	}

	if err := checkInstalled(server); err != nil {
		return err
	}

	privateIPs, err := s.ensurePrivateNetwork(ctx, server)
	if err != nil {
		return fmt.Errorf("failed to ensure private network: %w", err)
	}

	lbs, err := s.findControlPlaneLBs(ctx)
	if err != nil {
		return err
	}

	nodeIP, err := s.nodeIP(server, privateIPs)
	if err != nil {
		return err
	}

	if err := s.ensureControlPlaneLBs(ctx, lbs, nodeIP, false); err != nil {
		return fmt.Errorf("failed to ensure control-plane lbs: %w", err)
	}

	if err := s.ensureControlPlaneLBsACL(ctx, lbs, serverIPsToStrings(server.IPs), false); err != nil {
		return fmt.Errorf("failed to ensure control-plane lbs acls: %w", err)
	}

	s.SetProviderID(providerID(server))
	s.SetAddresses(machineAddresses(server, privateIPs))

	return nil
}

func (s *Service) Delete(ctx context.Context) error {
	zone, err := s.Zone()
	if err != nil {
		return nil
	}

	server, err := s.ScalewayClient.FindMetalServer(ctx, zone, s.ResourceTags())
	if err != nil {
		if client.IsNotFoundError(err) || client.IsZoneNotServedError(err) {
			return nil
		}
		return err
	}

	lbs, err := s.findControlPlaneLBs(ctx)
	if err := utilerrors.FilterOut(err, client.IsNotFoundError); err != nil {
		return err
	}

	if err := s.ensureControlPlaneLBsACL(ctx, lbs, nil, true); err != nil && !client.IsNotFoundError(err) {
		return fmt.Errorf("failed to ensure control-plane lbs acls: %w", err)
	}
	if s.IsControlPlane() {
		privateIPs, err := s.findPrivateNetworkIPs(ctx, server)
		if err != nil {
			return fmt.Errorf("failed to find private network ips: %w", err)
		}
		if nodeIP, err := s.nodeIP(server, privateIPs); err == nil {
			if err := s.ensureControlPlaneLBs(ctx, lbs, nodeIP, true); err != nil {
				return fmt.Errorf("failed to ensure control-plane lbs: %w", err)
			}
		}
	}

	if server.Status == baremetal.ServerStatusDeleting {
		return scaleway.WithTransientError(errors.New("server is being deleted"), time.Minute)
	}
	if err := s.ScalewayClient.DeleteMetalServer(ctx, zone, server.ID); err != nil {
		return err
	}
	return scaleway.WithTransientError(errors.New("server deletion has been requested"), time.Minute)
}

func (s *Service) createServer(ctx context.Context, zone scw.Zone) (*baremetal.Server, error) {
	logf.FromContext(ctx).Info("Creating Elastic Metal server", "serverName", s.ResourceName(), "zone", zone)

	offer, err := s.findOffer(ctx, zone)
	if err != nil {
		return nil, err
	}

	os, err := s.findOS(ctx, zone, offer)
	if err != nil {
		return nil, err
	}

	// Elastic Metal servers are billed once ordered, and the user data can
	// only be set once the server is delivered: make sure it can be composed
	// and fits in the user data size limit before ordering the server.
	if err := s.validateUserData(ctx, os.Name, zone); err != nil {
		return nil, fmt.Errorf("failed to validate user data before creating the server: %w", err)
	}

	optionIDs, err := s.optionIDs(offer)
	if err != nil {
		return nil, err
	}

	return s.ScalewayClient.CreateMetalServer(ctx, zone, s.ResourceName(), offer.ID, optionIDs, s.ResourceTags())
}

func (s *Service) ensureServer(ctx context.Context) (*baremetal.Server, error) {
	zone, err := s.Zone()
	if err != nil {
		return nil, err
	}
	server, err := s.ScalewayClient.FindMetalServer(ctx, zone, s.ResourceTags())
	switch {
	case err == nil:
		// Server found: nothing to do.
	case client.IsNotFoundError(err):
		if s.ScalewayMachine.Spec.ProviderID != "" {
			return nil, errors.New("providerID is already set on ScalewayMachine, but no existing server was found")
		}

		if s.ScalewayMachine.Spec.ElasticMetal.OS == (infrav1.ElasticMetalOS{}) {
			return nil, errors.New("elasticMetal.os is missing in ScalewayMachine spec")
		}
		server, err = s.createServer(ctx, zone)
		if err != nil {
			return nil, err
		}
	default:
		return nil, err
	}

	if server.Install == nil {
		if err := s.installServer(ctx, zone, server); err != nil {
			return nil, err
		}

		return nil, scaleway.WithTransientError(fmt.Errorf("OS installation of Elastic Metal server %s has been requested", server.ID), time.Minute)
	}

	return server, nil
}

func (s *Service) installServer(ctx context.Context, zone scw.Zone, server *baremetal.Server) error {

	if server.Status != baremetal.ServerStatusReady {
		return scaleway.WithTransientError(fmt.Errorf("server is not delivered yet (status %q)", server.Status), time.Minute)
	}

	vlanID, err := s.ensureServerPrivateNetwork(ctx, zone, server)
	if err != nil {
		return fmt.Errorf("failed to ensure private network: %w", err)
	}

	offer, err := s.findOffer(ctx, zone)
	if err != nil {
		return err
	}

	os, err := s.findOS(ctx, zone, offer)
	if err != nil {
		return err
	}

	userData, err := s.userData(ctx, os.Name, zone, server.ID, vlanID)
	if err != nil {
		return fmt.Errorf("failed to compose user data: %w", err)
	}

	if err := s.ScalewayClient.UpdateMetalServerUserData(ctx, zone, server.ID, userData); err != nil {
		return fmt.Errorf("failed to set user data: %w", err)
	}

	logf.FromContext(ctx).Info("Installing Elastic Metal server OS", "serverName", server.Name, "os", os.Name, "osVersion", os.Version)
	if _, err := s.ScalewayClient.InstallMetalServer(ctx, zone, server.ID, os.ID, s.ResourceName(), s.sshKeyIDs()); err != nil {
		return fmt.Errorf("failed to install OS: %w", err)
	}

	return nil
}

func (s *Service) ensureServerPrivateNetwork(ctx context.Context, zone scw.Zone, server *baremetal.Server) (*uint32, error) {
	if !s.HasPrivateNetwork() {
		return nil, nil
	}

	privateNetworkID, err := s.PrivateNetworkID()
	if err != nil {
		return nil, err
	}

	serverPNs, err := s.ScalewayClient.ListServerPrivateNetworks(ctx, zone, server.ID)
	if err != nil {
		return nil, err
	}

	var serverPN *baremetalv3.ServerPrivateNetwork
	for _, pn := range serverPNs {
		if pn.PrivateNetworkID == privateNetworkID {
			serverPN = pn
			break
		}
	}

	if serverPN == nil {
		if serverPN, err = s.attachServerPrivateNetwork(ctx, zone, server, privateNetworkID); err != nil {
			return nil, err
		}
	}

	if serverPN.Vlan == nil {

		return nil, scaleway.WithTransientError(fmt.Errorf("private network attachment of server %s has no VLAN ID yet", server.ID), 10*time.Second)
	}

	return serverPN.Vlan, nil
}

func (s *Service) attachServerPrivateNetwork(ctx context.Context, zone scw.Zone, server *baremetal.Server, privateNetworkID string) (*baremetalv3.ServerPrivateNetwork, error) {
	logf.FromContext(ctx).Info("Attaching Elastic Metal server to the Private Network", "serverName", server.Name)

	if optionErr := s.ensurePrivateNetworkOption(ctx, zone, server); optionErr != nil {
		return nil, optionErr
	}

	serverPN, err := s.ScalewayClient.AddServerPrivateNetwork(ctx, zone, server.ID, privateNetworkID)
	if err == nil {
		return serverPN, nil
	}

	return nil, fmt.Errorf("failed to attach Elastic Metal server %s to the Private Network: %w", server.ID, err)
}

func (s *Service) ensurePrivateNetworkOption(ctx context.Context, zone scw.Zone, server *baremetal.Server) error {
	for _, option := range server.Options {
		if option.PrivateNetwork == nil {
			continue
		}

		switch option.Status {
		case baremetal.ServerOptionOptionStatusOptionStatusEnable:
			return nil
		case baremetal.ServerOptionOptionStatusOptionStatusEnabling:
			return scaleway.WithTransientError(fmt.Errorf("the private network option of Elastic Metal server %s is being enabled", server.ID), 10*time.Second)
		default:
			return fmt.Errorf("the private network option of Elastic Metal server %s is in status %q", server.ID, option.Status)
		}
	}

	offer, err := s.findOffer(ctx, zone)
	if err != nil {
		return err
	}

	optionIndex := slices.IndexFunc(offer.Options, func(option *baremetal.OfferOptionOffer) bool {
		return option.Type == baremetal.OptionTypePrivateNetwork
	})
	if optionIndex == -1 {
		return fmt.Errorf("Elastic Metal offer %q does not support private networks", offer.Name)
	}

	logf.FromContext(ctx).Info("Enabling the private network option on Elastic Metal server", "serverName", server.Name)
	if _, err := s.ScalewayClient.InstallMetalServerOption(ctx, zone, server.ID, offer.Options[optionIndex].ID); err != nil {
		return fmt.Errorf("failed to enable the private network option on Elastic Metal server %s: %w", server.ID, err)
	}

	return scaleway.WithTransientError(fmt.Errorf("the private network option of Elastic Metal server %s is being enabled", server.ID), 10*time.Second)
}

func (s *Service) sshKeyIDs() []string {
	sshKeyIDs := make([]string, 0, len(s.ScalewayMachine.Spec.ElasticMetal.SSHKeyIDs))
	for _, sshKeyID := range s.ScalewayMachine.Spec.ElasticMetal.SSHKeyIDs {
		sshKeyIDs = append(sshKeyIDs, string(sshKeyID))
	}

	return sshKeyIDs
}

func (s *Service) findOffer(ctx context.Context, zone scw.Zone) (*baremetal.Offer, error) {
	subscriptionPeriod, ok := billingToSubscriptionPeriod[s.billing()]
	if !ok {
		return nil, fmt.Errorf("unknown billing mode %q", s.billing())
	}

	offer, err := s.ScalewayClient.FindOffer(ctx, zone, s.ScalewayMachine.Spec.CommercialType, subscriptionPeriod)
	if err != nil {
		if client.IsNotFoundError(err) {
			return nil, fmt.Errorf("did not find Elastic Metal offer %q with %q billing in zone %s: make sure the offer exists and is available with this billing mode", s.ScalewayMachine.Spec.CommercialType, s.billing(), zone)
		}

		return nil, err
	}

	if !offer.Enable {
		return nil, fmt.Errorf("Elastic Metal offer %q is currently not available", s.ScalewayMachine.Spec.CommercialType)
	}

	return offer, nil
}

func (s *Service) findOS(ctx context.Context, zone scw.Zone, offer *baremetal.Offer) (*baremetal.OS, error) {
	osRef := s.ScalewayMachine.Spec.ElasticMetal.OS

	var os *baremetal.OS
	switch {
	case osRef.ID != "":
		var err error
		os, err = s.ScalewayClient.GetOS(ctx, zone, string(osRef.ID))
		if err != nil {
			return nil, fmt.Errorf("failed to get OS %s: %w", osRef.ID, err)
		}
	case osRef.Name != "":
		var err error
		os, err = s.ScalewayClient.FindOS(ctx, zone, offer.ID, osRef.Name, osRef.Version)
		if err != nil {
			if client.IsNotFoundError(err) {
				return nil, fmt.Errorf("did not find OS %q version %q in the Elastic Metal OS catalog (compatible with offer %q): only Ubuntu is supported", osRef.Name, osRef.Version, offer.Name)
			}

			return nil, err
		}
	default:
		return nil, errors.New("no OS found in ScalewayMachine spec: either an id, or a name and a version must be defined")
	}

	if !isSupportedOS(os.Name) {
		return nil, fmt.Errorf("OS %q version %q is not supported: only Ubuntu is supported on Elastic Metal machines", os.Name, os.Version)
	}

	if !os.CloudInitSupported {
		return nil, fmt.Errorf("OS %q version %q does not support cloud-init: it cannot be used to run Kubernetes", os.Name, os.Version)
	}

	if slices.Contains(offer.IncompatibleOsIDs, os.ID) {
		return nil, fmt.Errorf("OS %q version %q is not compatible with Elastic Metal offer %q", os.Name, os.Version, offer.Name)
	}

	return os, nil
}

func (s *Service) optionIDs(offer *baremetal.Offer) ([]string, error) {
	if !s.HasPrivateNetwork() {
		return nil, nil
	}

	optionIndex := slices.IndexFunc(offer.Options, func(option *baremetal.OfferOptionOffer) bool {
		return option.Type == baremetal.OptionTypePrivateNetwork
	})

	if optionIndex == -1 {
		return nil, fmt.Errorf("Elastic Metal offer %q does not support private networks", offer.Name)
	}

	option := offer.Options[optionIndex]
	if option.Enabled {
		// The option is already included by default in the offer.
		return nil, nil
	}

	return []string{option.ID}, nil
}

func (s *Service) userData(ctx context.Context, osName string, zone scw.Zone, serverID string, vlanID *uint32) ([]byte, error) {
	bootstrapData, err := s.GetBootstrapData(ctx)
	if err != nil {
		return nil, err
	}

	provisioning, err := provisioningCloudConfig(osName, s.KubernetesVersion(), ptr.Deref(s.ScalewayMachine.Spec.ElasticMetal.Provisioning, infrav1.ElasticMetalProvisioning{}), vlanID)
	if err != nil {
		return nil, err
	}

	return composeUserData(provisioning, bootstrapData, zone, serverID, s.ResourceName())
}

const (
	placeholderServerID = "00000000-0000-0000-0000-000000000000"
	placeholderVlanID   = uint32(4094)
)

// userDataSizeMargin is the margin kept under the user data size limit when
// the user data is validated before the server is ordered.
const userDataSizeMargin = 12

// validateUserData composes the user data of the server, with placeholders for
// the server and VLAN IDs, to report invalid bootstrap data or user data that
// does not fit in the Elastic Metal size limit before the server is ordered.
func (s *Service) validateUserData(ctx context.Context, osName string, zone scw.Zone) error {
	var vlanID *uint32
	if s.HasPrivateNetwork() {
		vlanID = new(placeholderVlanID)
	}

	userData, err := s.userData(ctx, osName, zone, placeholderServerID, vlanID)
	if err != nil {
		return err
	}

	if len(userData) > maxUserDataSize-userDataSizeMargin {
		return fmt.Errorf("the composed user data is %d bytes, which is too close to the Elastic Metal user data limit of %d bytes", len(userData), maxUserDataSize)
	}

	return nil
}

// ensurePrivateNetwork attaches the server to the cluster's private network,
// and returns its private IPs.
func (s *Service) ensurePrivateNetwork(ctx context.Context, server *baremetal.Server) ([]*ipam.IP, error) {
	if !s.HasPrivateNetwork() {
		return nil, nil
	}

	privateNetworkID, err := s.PrivateNetworkID()
	if err != nil {
		return nil, err
	}

	serverPNs, err := s.ScalewayClient.ListServerPrivateNetworks(ctx, server.Zone, server.ID)
	if err != nil {
		return nil, err
	}

	serverPNIndex := slices.IndexFunc(serverPNs, func(serverPN *baremetalv3.ServerPrivateNetwork) bool {
		return serverPN.PrivateNetworkID == privateNetworkID
	})

	var serverPN *baremetalv3.ServerPrivateNetwork
	if serverPNIndex == -1 {
		serverPN, err = s.ScalewayClient.AddServerPrivateNetwork(ctx, server.Zone, server.ID, privateNetworkID)
		if err != nil {
			return nil, err
		}
	} else {
		serverPN = serverPNs[serverPNIndex]
	}

	if serverPN.Status != baremetalv3.ServerPrivateNetworkStatusAttached {
		return nil, scaleway.WithTransientError(fmt.Errorf("private network is %q", serverPN.Status), 10*time.Second)
	}

	privateIPs, err := s.ScalewayClient.FindBaremetalPrivateNICIPs(ctx, serverPN.ID)
	if err != nil {
		return nil, err
	}

	if len(privateIPs) == 0 {
		return nil, scaleway.WithTransientError(errors.New("no private IP available in IPAM yet"), time.Second)
	}

	return privateIPs, nil
}

// findPrivateNetworkIPs returns the IPs of the server in the cluster's private
// network, without attaching anything.
func (s *Service) findPrivateNetworkIPs(ctx context.Context, server *baremetal.Server) ([]*ipam.IP, error) {
	if !s.HasPrivateNetwork() {
		return nil, nil
	}

	serverPNs, err := s.ScalewayClient.ListServerPrivateNetworks(ctx, server.Zone, server.ID)
	if err != nil {
		return nil, err
	}
	privateNetworkID := string(s.ScalewayCluster.Status.Network.PrivateNetworkID)
	if privateNetworkID == "" {
		logf.FromContext(ctx).Info("Private network ID not found in ScalewayCluster status, looking up IPs of all private network attachments")
	}

	var privateIPs []*ipam.IP

	for _, serverPN := range serverPNs {
		if privateNetworkID != "" && serverPN.PrivateNetworkID != privateNetworkID {
			continue
		}

		ips, err := s.ScalewayClient.FindBaremetalPrivateNICIPs(ctx, serverPN.ID)
		if err != nil {
			return nil, err
		}

		privateIPs = append(privateIPs, ips...)
	}

	return privateIPs, nil
}

func (s *Service) nodeIP(server *baremetal.Server, privateIPs []*ipam.IP) (string, error) {
	if s.HasPrivateNetwork() {
		for _, ip := range privateIPs {
			return ip.Address.IP.String(), nil
		}

		return "", errors.New("did not find a Private IPv4")
	}

	v4Index := slices.IndexFunc(server.IPs, func(ip *baremetal.IP) bool {
		return ip.Version == baremetal.IPVersionIPv4
	})
	if v4Index == -1 {
		return "", errors.New("did not find a Public IPv4")
	}

	return server.IPs[v4Index].Address.String(), nil
}

func (s *Service) findControlPlaneLBs(ctx context.Context) ([]*lb.LB, error) {
	zone, err := s.ScalewayClient.GetZoneOrDefault(string(s.ScalewayCluster.Spec.Network.ControlPlaneLoadBalancer.LoadBalancer.Zone))
	if err != nil {
		return nil, err
	}

	mainLB, err := s.ScalewayClient.FindLB(ctx, zone, s.Cluster.ResourceTags(servicelb.CAPSMainLBTag))
	if err != nil {
		return nil, err
	}

	extraLBs, err := s.ScalewayClient.FindLBs(ctx, s.Cluster.ResourceTags(servicelb.CAPSExtraLBTag))
	if err != nil {
		return nil, err
	}

	return append(extraLBs, mainLB), nil
}

func (s *Service) ensureControlPlaneLBs(ctx context.Context, lbs []*lb.LB, nodeIP string, deletion bool) error {
	if !s.IsControlPlane() {
		return nil
	}

	for _, loadbalancer := range lbs {
		if loadbalancer.Status == lb.LBStatusDeleting {
			continue
		}

		backends, err := s.ScalewayClient.ListBackends(ctx, loadbalancer.Zone, loadbalancer.ID)
		if err != nil {
			return err
		}

		// Make sure we have the expected number of backends: 1 per additional port + 1 for the API server port.
		if len(backends) != len(s.ScalewayCluster.Spec.Network.ControlPlaneLoadBalancer.AdditionalPorts)+1 {
			return fmt.Errorf("unexpected number of backends found on loadbalancer %s: expected %d, got %d",
				loadbalancer.ID,
				len(s.ScalewayCluster.Spec.Network.ControlPlaneLoadBalancer.AdditionalPorts)+1,
				len(backends),
			)
		}

		for _, backend := range backends {
			switch {
			case deletion && slices.Contains(backend.Pool, nodeIP):
				if err := s.ScalewayClient.RemoveBackendServer(ctx, loadbalancer.Zone, backend.ID, nodeIP); err != nil {
					return err
				}
			case !deletion && !slices.Contains(backend.Pool, nodeIP):
				if err := s.ScalewayClient.AddBackendServer(ctx, loadbalancer.Zone, backend.ID, nodeIP); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func (s *Service) ensureControlPlaneLBsACL(ctx context.Context, lbs []*lb.LB, publicIPs []string, delete bool) error {
	for _, loadbalancer := range lbs {
		if loadbalancer.Status == lb.LBStatusDeleting {
			continue
		}

		frontends, err := s.ScalewayClient.ListFrontends(ctx, loadbalancer.Zone, loadbalancer.ID)
		if err != nil {
			if delete && client.IsNotFoundError(err) {
				continue
			}

			return err
		}
		if len(frontends) != len(s.ScalewayCluster.Spec.Network.ControlPlaneLoadBalancer.AdditionalPorts)+1 {
			return fmt.Errorf("unexpected number of frontends found on loadbalancer %s: expected %d, got %d",
				loadbalancer.ID,
				len(s.ScalewayCluster.Spec.Network.ControlPlaneLoadBalancer.AdditionalPorts)+1,
				len(frontends),
			)
		}

		for _, frontend := range frontends {
			acl, err := s.ScalewayClient.FindLBACLByName(ctx, loadbalancer.Zone, frontend.ID, s.ResourceName())
			if err := utilerrors.FilterOut(err, client.IsNotFoundError); err != nil {
				return err
			}
			if len(publicIPs) == 0 {
				if acl != nil {
					if err := s.ScalewayClient.DeleteLBACL(ctx, loadbalancer.Zone, acl.ID); err != nil {
						return err
					}
				}

				continue
			}

			if acl == nil {
				if err := s.ScalewayClient.CreateLBACL(ctx,
					loadbalancer.Zone,
					frontend.ID,
					s.ResourceName(),
					machineACLIndex,
					lb.ACLActionTypeAllow,
					publicIPs,
				); err != nil {
					return err
				}

				continue
			}

			if acl.Match == nil || !lbutil.IPsEqual(acl.Match.IPSubnet, scw.StringSlicePtr(publicIPs)) {
				if err := s.ScalewayClient.UpdateLBACL(
					ctx,
					loadbalancer.Zone,
					acl.ID,
					s.ResourceName(),
					machineACLIndex,
					lb.ACLActionTypeAllow,
					publicIPs,
				); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func machineAddresses(server *baremetal.Server, privateIPs []*ipam.IP) []clusterv1.MachineAddress {
	addresses := make([]clusterv1.MachineAddress, 0, len(server.IPs)+len(privateIPs)+2)
	addresses = append(addresses, clusterv1.MachineAddress{
		Type:    clusterv1.MachineHostName,
		Address: server.Name,
	})

	for _, publicIP := range server.IPs {
		addresses = append(addresses, clusterv1.MachineAddress{
			Type:    clusterv1.MachineExternalIP,
			Address: publicIP.Address.String(),
		})
	}

	if len(server.IPs) > 0 {
		addresses = append(addresses, clusterv1.MachineAddress{
			Type:    clusterv1.MachineExternalDNS,
			Address: fmt.Sprintf("%s.pub.baremetal.scw.cloud", server.ID),
		})
	}

	for _, privateIP := range privateIPs {
		addresses = append(addresses, clusterv1.MachineAddress{
			Type:    clusterv1.MachineInternalIP,
			Address: privateIP.Address.IP.String(),
		})
	}

	return addresses
}

func checkInstalled(server *baremetal.Server) error {
	switch {
	case server.Install == nil:
		return scaleway.WithTransientError(fmt.Errorf("OS of Elastic Metal server %s is not installed yet", server.ID), time.Minute)
	case server.Install.Status == baremetal.ServerInstallStatusError:
		return fmt.Errorf("OS installation of Elastic Metal server %s failed", server.ID)
	case server.Install.Status != baremetal.ServerInstallStatusCompleted:
		return scaleway.WithTransientError(fmt.Errorf("OS of Elastic Metal server %s is being installed (status %q)", server.ID, server.Install.Status), time.Minute)
	case server.Status != baremetal.ServerStatusReady:
		return scaleway.WithTransientError(fmt.Errorf("server is not ready yet (status %q)", server.Status), time.Minute)
	}

	return nil
}

func providerID(server *baremetal.Server) string {
	return fmt.Sprintf("%s/%s/%s", elasticMetalProviderIDPrefix, server.Zone, server.ID)
}

func serverIPsToStrings(ips []*baremetal.IP) []string {
	out := make([]string, 0, len(ips))

	for _, ip := range ips {
		out = append(out, ip.Address.String())
	}

	return out
}
