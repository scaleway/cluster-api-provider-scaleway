package client

import (
	"fmt"
	"slices"

	baremetal "github.com/scaleway/scaleway-sdk-go/api/baremetal/v1"
	baremetalv3 "github.com/scaleway/scaleway-sdk-go/api/baremetal/v3"
	"github.com/scaleway/scaleway-sdk-go/api/block/v1"
	domain "github.com/scaleway/scaleway-sdk-go/api/domain/v2beta1"
	"github.com/scaleway/scaleway-sdk-go/api/instance/v1"
	"github.com/scaleway/scaleway-sdk-go/api/ipam/v1"
	"github.com/scaleway/scaleway-sdk-go/api/k8s/v1"
	"github.com/scaleway/scaleway-sdk-go/api/lb/v1"
	"github.com/scaleway/scaleway-sdk-go/api/marketplace/v2"
	"github.com/scaleway/scaleway-sdk-go/api/vpc/v2"
	"github.com/scaleway/scaleway-sdk-go/api/vpcgw/v2"
	"github.com/scaleway/scaleway-sdk-go/scw"

	"github.com/scaleway/cluster-api-provider-scaleway/internal/version"
)

const (
	createdByTag         = "created-by=cluster-api-provider-scaleway"
	createdByDescription = "Created by cluster-api-provider-scaleway"
)

var userAgent = "cluster-api-provider-scaleway/" + version.Version

var _ Interface = &Client{}

// Client is a wrapper over scaleway-sdk-go to access Scaleway Product APIs in
// a specific region and project.
type Client struct {
	// Client scope.
	projectID string
	region    scw.Region

	// Exposed config.
	secretKey string

	// standaloneMachines indicates the machines use public connectivity only, and
	// can be in any zone, in any region.
	standaloneMachines bool

	// Product APIs
	vpc         VPCAPI
	vpcgw       VPCGWAPI
	lb          LBAPI
	domain      DomainAPI
	instance    InstanceAPI
	metal       MetalAPI
	metalPN     MetalPNAPI
	block       BlockAPI
	marketplace MarketplaceAPI
	ipam        IPAMAPI
	k8s         K8sAPI
}

// Option customizes the behavior of a Client.
type Option func(*Client)

// WithStandaloneMachines indicates the machines of the cluster are not
// attached to a Private Network: they use public connectivity only, and can
// be in any zone, in any region, like Elastic Metal machines.
func WithStandaloneMachines() Option {
	return func(c *Client) {
		c.standaloneMachines = true
	}
}

// New returns a new Scaleway client based on the provided region and secretData.
// The secret data must contain a default projectID and credentials.
func New(region scw.Region, projectID string, secretData map[string][]byte, options ...Option) (*Client, error) {
	accessKey := string(secretData[scw.ScwAccessKeyEnv])
	if accessKey == "" {
		return nil, fmt.Errorf("field %s is missing in secret", scw.ScwAccessKeyEnv)
	}

	secretKey := string(secretData[scw.ScwSecretKeyEnv])
	if secretKey == "" {
		return nil, fmt.Errorf("field %s is missing in secret", scw.ScwSecretKeyEnv)
	}

	opts := []scw.ClientOption{
		scw.WithAuth(accessKey, secretKey),
		scw.WithDefaultProjectID(projectID),
		scw.WithDefaultRegion(region),
		scw.WithUserAgent(userAgent),
	}

	if apiURL := string(secretData[scw.ScwAPIURLEnv]); apiURL != "" {
		opts = append(opts, scw.WithAPIURL(apiURL))
	}

	client, err := scw.NewClient(opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create scaleway-sdk-go client: %w", err)
	}

	c := &Client{
		projectID:   projectID,
		region:      region,
		secretKey:   secretKey,
		vpc:         vpc.NewAPI(client),
		vpcgw:       vpcgw.NewAPI(client),
		lb:          lb.NewZonedAPI(client),
		domain:      domain.NewAPI(client),
		instance:    instance.NewAPI(client),
		metal:       baremetal.NewAPI(client),
		metalPN:     baremetalv3.NewPrivateNetworkAPI(client),
		block:       block.NewAPI(client),
		marketplace: marketplace.NewAPI(client),
		ipam:        ipam.NewAPI(client),
		k8s:         k8s.NewAPI(client),
	}

	for _, option := range options {
		option(c)
	}

	return c, nil
}

// TagsWithoutCreatedBy returns tags on a Scaleway resource, without the "created-by=..."
// tag that is automatically added by the client.
func TagsWithoutCreatedBy(tags []string) []string {
	return slices.DeleteFunc(tags, func(s string) bool { return s == createdByTag })
}

func matchTags(tags []string, wantedTags []string) bool {
	for _, tag := range wantedTags {
		if !slices.Contains(tags, tag) {
			return false
		}
	}

	return true
}

func validateTags(tags []string) error {
	if len(tags) == 0 {
		return fmt.Errorf("tags cannot be empty")
	}

	return nil
}
