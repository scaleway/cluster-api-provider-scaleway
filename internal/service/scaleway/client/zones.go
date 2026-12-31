package client

import (
	"fmt"
	"slices"

	"github.com/scaleway/scaleway-sdk-go/scw"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
)

type Zones interface {
	GetZoneOrDefault(zone string) (scw.Zone, error)
	GetZoneOrDefaultForMachine(zone string, machineType infrav1.MachineType) (scw.Zone, error)
	GetZones() []scw.Zone
	GetAllZones() []scw.Zone
	GetMachineZones() []scw.Zone
}

// GetZoneOrDefault parses the provided zone, or returns the default zone if empty.
func (c *Client) GetZoneOrDefault(zone string) (scw.Zone, error) {
	return c.GetZoneOrDefaultForMachine(zone, infrav1.MachineTypeInstance)
}

func (c *Client) GetZoneOrDefaultForMachine(zone string, machineType infrav1.MachineType) (scw.Zone, error) {
	if zone == "" {
		if machineType == infrav1.MachineTypeElasticMetal {
			return c.productZones(c.metal)[0], nil
		}
		return c.productZones(c.instance)[0], nil
	}
	providedZone, err := scw.ParseZone(zone)
	if err != nil {
		return "", fmt.Errorf("zone %s is not valid: %w", zone, err)
	}

	return providedZone, nil
}

// GetZones returns the available Instance zones in the region of the client.
func (c *Client) GetZones() []scw.Zone {
	return c.productZones(c.instance)
}

// GetAllZones returns the available Instance zones in all regions.
func (c *Client) GetAllZones() []scw.Zone {
	return c.instance.Zones()
}

// GetMachineZones returns the zones where the machines of the cluster can be placed
func (c *Client) GetMachineZones() []scw.Zone {
	zones := slices.Concat(c.instance.Zones(), c.metal.Zones())
	if !c.standaloneMachines {
		zones = c.regionZones(zones)
	}
	slices.Sort(zones)

	return slices.Compact(zones)
}

type zonesGetter interface {
	Zones() []scw.Zone
}

func (c *Client) productZones(productAPI zonesGetter) []scw.Zone {
	return c.regionZones(productAPI.Zones())
}

func (c *Client) regionZones(zones []scw.Zone) []scw.Zone {
	regionZones := make([]scw.Zone, 0)

	for _, zone := range zones {
		if r, _ := zone.Region(); r == c.region {
			regionZones = append(regionZones, zone)
		}
	}

	if len(regionZones) == 0 {
		regionZones = append(regionZones, scw.Zone(fmt.Sprintf("%s-1", c.region)))
	}

	return regionZones
}

// validateZone validates that the given zone is served by the given product API.
func (c *Client) validateZone(productAPI zonesGetter, zone scw.Zone) error {
	zones := productAPI.Zones()

	regionZones := c.regionZones(zones)
	if slices.Contains(regionZones, zone) {
		return nil
	}

	// The zone is served by the product API, but in another region.
	if slices.Contains(zones, zone) {
		return newZoneNotServedError("zone %s must be one of the following zones (%s)", zone, regionZones)
	}

	return newZoneNotServedError("zone %s is not served by the product API, it must be one of the following zones (%s)", zone, regionZones)
}

func (c *Client) validateMachineZone(productAPI zonesGetter, zone scw.Zone) error {
	if c.standaloneMachines {
		zones := productAPI.Zones()
		if slices.Contains(zones, zone) || slices.Contains(c.regionZones(zones), zone) {
			return nil
		}
		return newZoneNotServedError("zone %s is not served by the product API, it must be one of the following zones (%s)", zone, zones)
	}
	return c.validateZone(productAPI, zone)
}
