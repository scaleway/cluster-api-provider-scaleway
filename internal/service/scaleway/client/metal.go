package client

import (
	"context"
	"fmt"
	"slices"
	"strings"

	baremetal "github.com/scaleway/scaleway-sdk-go/api/baremetal/v1"
	baremetalv3 "github.com/scaleway/scaleway-sdk-go/api/baremetal/v3"
	"github.com/scaleway/scaleway-sdk-go/scw"
)

type MetalAPI interface {
	zonesGetter

	ListServers(req *baremetal.ListServersRequest, opts ...scw.RequestOption) (*baremetal.ListServersResponse, error)
	CreateServer(req *baremetal.CreateServerRequest, opts ...scw.RequestOption) (*baremetal.Server, error)
	UpdateServer(req *baremetal.UpdateServerRequest, opts ...scw.RequestOption) (*baremetal.Server, error)
	InstallServer(req *baremetal.InstallServerRequest, opts ...scw.RequestOption) (*baremetal.Server, error)
	DeleteServer(req *baremetal.DeleteServerRequest, opts ...scw.RequestOption) (*baremetal.Server, error)
	AddOptionServer(req *baremetal.AddOptionServerRequest, opts ...scw.RequestOption) (*baremetal.Server, error)
	ListOffers(req *baremetal.ListOffersRequest, opts ...scw.RequestOption) (*baremetal.ListOffersResponse, error)
	ListOS(req *baremetal.ListOSRequest, opts ...scw.RequestOption) (*baremetal.ListOSResponse, error)
	GetOS(req *baremetal.GetOSRequest, opts ...scw.RequestOption) (*baremetal.OS, error)
}

type MetalPNAPI interface {
	zonesGetter

	AddServerPrivateNetwork(req *baremetalv3.PrivateNetworkAPIAddServerPrivateNetworkRequest, opts ...scw.RequestOption) (*baremetalv3.ServerPrivateNetwork, error)
	ListServerPrivateNetworks(req *baremetalv3.PrivateNetworkAPIListServerPrivateNetworksRequest, opts ...scw.RequestOption) (*baremetalv3.ListServerPrivateNetworksResponse, error)
}

type Metal interface {
	FindMetalServer(ctx context.Context, zone scw.Zone, tags []string) (*baremetal.Server, error)
	CreateMetalServer(ctx context.Context, zone scw.Zone, name, offerID string, optionIDs, tags []string) (*baremetal.Server, error)
	UpdateMetalServerUserData(ctx context.Context, zone scw.Zone, serverID string, userData []byte) error
	InstallMetalServer(ctx context.Context, zone scw.Zone, serverID, osID, hostname string, sshKeyIDs []string) (*baremetal.Server, error)
	DeleteMetalServer(ctx context.Context, zone scw.Zone, serverID string) error
	InstallMetalServerOption(ctx context.Context, zone scw.Zone, serverID, optionID string) (*baremetal.Server, error)
	FindOffer(ctx context.Context, zone scw.Zone, name string, subscriptionPeriod baremetal.OfferSubscriptionPeriod) (*baremetal.Offer, error)
	FindOS(ctx context.Context, zone scw.Zone, offerID, name, version string) (*baremetal.OS, error)
	GetOS(ctx context.Context, zone scw.Zone, osID string) (*baremetal.OS, error)
	AddServerPrivateNetwork(ctx context.Context, zone scw.Zone, serverID, privateNetworkID string) (*baremetalv3.ServerPrivateNetwork, error)
	ListServerPrivateNetworks(ctx context.Context, zone scw.Zone, serverID string) ([]*baremetalv3.ServerPrivateNetwork, error)
}

// matchOSVersion returns true if the given catalog OS.
func matchOSVersion(catalogVersion, version string) bool {
	if strings.EqualFold(catalogVersion, version) {
		return true
	}

	for _, separator := range []string{" ", " ("} {
		if strings.HasPrefix(strings.ToLower(catalogVersion), strings.ToLower(version)+separator) {
			return true
		}
	}

	return false
}

// FindMetalServer finds an existing Elastic Metal server by tags.
// It returns ErrNoItemFound if no matching server is found.

func (c *Client) FindMetalServer(ctx context.Context, zone scw.Zone, tags []string) (*baremetal.Server, error) {
	if err := validateTags(tags); err != nil {
		return nil, err
	}

	resp, err := c.metal.ListServers(&baremetal.ListServersRequest{
		Tags:      tags,
		ProjectID: &c.projectID,
		Zone:      zone,
	}, scw.WithContext(ctx), scw.WithAllPages())
	if err != nil {
		if zoneErr := c.validateMachineZone(c.metal, zone); zoneErr != nil && isRejectedRequestError(err) {
			return nil, zoneErr
		}

		return nil, newCallError("ListServers", err)
	}
	servers := slices.DeleteFunc(resp.Servers, func(server *baremetal.Server) bool {
		return !matchTags(server.Tags, tags)
	})

	switch len(servers) {
	case 0:
		return nil, ErrNoItemFound
	case 1:
		return servers[0], nil
	default:
		return nil, fmt.Errorf("%w: found %d servers with tags %s", ErrTooManyItemsFound, len(servers), tags)
	}
}

// CreateMetalServer creates an Elastic Metal server with the given offer and
// options, without installing its OS.
func (c *Client) CreateMetalServer(ctx context.Context, zone scw.Zone, name, offerID string, optionIDs, tags []string) (*baremetal.Server, error) {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return nil, err
	}
	server, err := c.metal.CreateServer(&baremetal.CreateServerRequest{
		Zone:      zone,
		OfferID:   offerID,
		ProjectID: &c.projectID,
		Name:      name,
		Tags:      append(tags, createdByTag),
		OptionIDs: optionIDs,
	}, scw.WithContext(ctx))
	if err != nil {
		return nil, newCallError("CreateServer", err)
	}

	return server, nil
}

// UpdateMetalServerUserData sets the cloud-init user data of an Elastic Metal server.
func (c *Client) UpdateMetalServerUserData(ctx context.Context, zone scw.Zone, serverID string, userData []byte) error {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return err
	}
	if _, err := c.metal.UpdateServer(&baremetal.UpdateServerRequest{
		Zone:     zone,
		ServerID: serverID,
		UserData: &userData,
	}, scw.WithContext(ctx)); err != nil {
		return newCallError("UpdateServer", err)
	}

	return nil
}

// InstallMetalServer installs the given OS on a delivered Elastic Metal server.
func (c *Client) InstallMetalServer(ctx context.Context, zone scw.Zone, serverID, osID, hostname string, sshKeyIDs []string) (*baremetal.Server, error) {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return nil, err
	}

	server, err := c.metal.InstallServer(&baremetal.InstallServerRequest{
		Zone:      zone,
		ServerID:  serverID,
		OsID:      osID,
		Hostname:  hostname,
		SSHKeyIDs: sshKeyIDs,
	}, scw.WithContext(ctx))
	if err != nil {
		return nil, newCallError("InstallServer", err)
	}

	return server, nil
}

// DeleteMetalServer deletes an Elastic Metal server.
func (c *Client) DeleteMetalServer(ctx context.Context, zone scw.Zone, serverID string) error {
	if _, err := c.metal.DeleteServer(&baremetal.DeleteServerRequest{
		Zone:     zone,
		ServerID: serverID,
	}, scw.WithContext(ctx)); err != nil {
		return newCallError("DeleteServer", err)
	}
	return nil
}

// InstallMetalServerOption enables an option on an Elastic Metal server.
func (c *Client) InstallMetalServerOption(ctx context.Context, zone scw.Zone, serverID, optionID string) (*baremetal.Server, error) {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return nil, err
	}

	server, err := c.metal.AddOptionServer(&baremetal.AddOptionServerRequest{
		Zone:     zone,
		ServerID: serverID,
		OptionID: optionID,
	}, scw.WithContext(ctx))
	if err != nil {
		return nil, newCallError("AddOptionServer", err)
	}

	return server, nil
}

// FindOffer finds an Elastic Metal offer by name and subscription period.
func (c *Client) FindOffer(ctx context.Context, zone scw.Zone, name string, subscriptionPeriod baremetal.OfferSubscriptionPeriod) (*baremetal.Offer, error) {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return nil, err
	}

	resp, err := c.metal.ListOffers(&baremetal.ListOffersRequest{
		Zone:               zone,
		Name:               &name,
		SubscriptionPeriod: subscriptionPeriod,
	}, scw.WithContext(ctx), scw.WithAllPages())
	if err != nil {
		return nil, newCallError("ListOffers", err)
	}

	// Filter out all offers that have the wrong name or subscription period.
	offers := slices.DeleteFunc(resp.Offers, func(offer *baremetal.Offer) bool {
		return offer.Name != name || offer.SubscriptionPeriod != subscriptionPeriod
	})

	switch len(offers) {
	case 0:
		return nil, ErrNoItemFound
	case 1:
		return offers[0], nil
	default:
		return nil, fmt.Errorf("%w: found %d offers with name %s", ErrTooManyItemsFound, len(offers), name)
	}
}

// FindOS finds an Elastic Metal OS by name and version.
func (c *Client) FindOS(ctx context.Context, zone scw.Zone, offerID, name, version string) (*baremetal.OS, error) {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return nil, err
	}
	req := &baremetal.ListOSRequest{
		Zone: zone,
	}
	if offerID != "" {
		req.OfferID = &offerID
	}
	resp, err := c.metal.ListOS(req, scw.WithContext(ctx), scw.WithAllPages())
	if err != nil {
		return nil, newCallError("ListOS", err)
	}

	// Filter out all OSes that have the wrong name or version.
	oses := slices.DeleteFunc(resp.Os, func(os *baremetal.OS) bool {
		return !strings.EqualFold(os.Name, name) || !matchOSVersion(os.Version, version)
	})

	switch len(oses) {
	case 0:
		return nil, ErrNoItemFound
	case 1:
		return oses[0], nil
	default:
		return nil, fmt.Errorf("%w: found %d OSes with name %s and version %s", ErrTooManyItemsFound, len(oses), name, version)
	}
}

// GetOS returns the Elastic Metal OS with the given ID.
func (c *Client) GetOS(ctx context.Context, zone scw.Zone, osID string) (*baremetal.OS, error) {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return nil, err
	}

	os, err := c.metal.GetOS(&baremetal.GetOSRequest{
		Zone: zone,
		OsID: osID,
	}, scw.WithContext(ctx))
	if err != nil {
		return nil, newCallError("GetOS", err)
	}

	return os, nil
}

// AddServerPrivateNetwork attaches an Elastic Metal server to a Private Network.
func (c *Client) AddServerPrivateNetwork(ctx context.Context, zone scw.Zone, serverID, privateNetworkID string) (*baremetalv3.ServerPrivateNetwork, error) {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return nil, err
	}

	serverPN, err := c.metalPN.AddServerPrivateNetwork(&baremetalv3.PrivateNetworkAPIAddServerPrivateNetworkRequest{
		Zone:             zone,
		ServerID:         serverID,
		PrivateNetworkID: privateNetworkID,
	}, scw.WithContext(ctx))
	if err != nil {
		return nil, newCallError("AddServerPrivateNetwork", err)
	}

	return serverPN, nil
}

// ListServerPrivateNetworks lists the Private Networks attached to an Elastic Metal server.
func (c *Client) ListServerPrivateNetworks(ctx context.Context, zone scw.Zone, serverID string) ([]*baremetalv3.ServerPrivateNetwork, error) {
	if err := c.validateMachineZone(c.metal, zone); err != nil {
		return nil, err
	}

	resp, err := c.metalPN.ListServerPrivateNetworks(&baremetalv3.PrivateNetworkAPIListServerPrivateNetworksRequest{
		Zone:     zone,
		ServerID: &serverID,
	}, scw.WithContext(ctx), scw.WithAllPages())
	if err != nil {
		return nil, newCallError("ListServerPrivateNetworks", err)
	}

	return resp.ServerPrivateNetworks, nil
}
