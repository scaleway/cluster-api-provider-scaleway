# ScalewayCluster

The `ScalewayCluster` resource provisions the necessary Scaleway infrastructure
to make the Kubernetes workload cluster work. This may include [Load Balancers](https://www.scaleway.com/en/load-balancer/),
[Private Networks](https://www.scaleway.com/en/vpc/), [Public Gateways](https://www.scaleway.com/en/public-gateway/),
and more, depending on the configuration of the `ScalewayCluster`.

This document describes the various configuration options you can set to enable or disable
important features on a `ScalewayCluster`.

## Minimal ScalewayCluster

The `ScalewayCluster` with the minimum options looks like this:

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  projectID: 11111111-1111-1111-1111-111111111111
  region: fr-par
  scalewaySecretName: my-scaleway-secret
```

The `projectID`, `region` and `scalewaySecretName` fields are **required**.

The `projectID` and `region` fields are **immutable**, they cannot be updated after creation.

The `scalewaySecretName` field must contain the name of an existing `Secret` inside the
namespace of the `ScalewayCluster`. For more information about this secret, please refer
to the [Scaleway Secret documentation](secret.md).

## Failure domains

The `failureDomains` field allows you to set the Scaleway availability zones where the
control-plane nodes will be deployed. The specified availability zones must be
Instance or Elastic Metal zones in the same region as the region specified in the
`region` field. When the cluster has no Private Network, its machines use public
connectivity only, and the availability zones can be in any region. When omitted,
all Instance availability zones in the specified region are automatically eligible
for hosting control-plane nodes.

> [!IMPORTANT]
> Elastic Metal is not available in all the Instance availability zones. When the
> control plane runs on Elastic Metal, always set `failureDomains` to zones where
> Elastic Metal is available: otherwise, control-plane machines may be placed in
> zones where their server cannot be created.

> [!WARNING]
> Pricing of Scaleway products may differ between availability zones. For better
> cost predictability, it is recommended to always set your desired `failureDomains`.

You can find the current failure domains of a `ScalewayCluster` by running this command:

```bash
$ kubectl get scalewaycluster my-cluster --template='{{.status.failureDomains}}'
map[fr-par-1:map[controlPlane:true] fr-par-2:map[controlPlane:true] fr-par-3:map[controlPlane:true]]
```

Here is an example of `ScalewayCluster` with the failure domains set to `fr-par-1` and `fr-par-2`:

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  region: fr-par
  failureDomains:
    - fr-par-1
    - fr-par-2
  # some fields were omitted...
```

## Other features

### DNS

The Scaleway provider can manage a DNS zone and maintain a set of records up-to-date
with the addresses of the control-plane Load Balancers, using the `network.controlPlaneDNS` field.
If the Load Balancer of the control plane is private, this will configure the DNS zone
of the VPC. Otherwise, this will configure a *public* Scaleway DNS zone. It is not possible
to configure both a public and private zone.

The `network.controlPlaneDNS` field is **immutable**, it cannot be updated after creation.

#### Public DNS

In this example, the FQDN `my-cluster.subdomain.your-domain.com` will have `A` record(s)
configured to point to the Load Balancer IP address(es).

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  network:
    controlPlaneDNS:
      domain: subdomain.your-domain.com
      name: my-cluster
    controlPlaneLoadBalancer:
      private: false # This MUST not be true.
  # some fields were omitted...
```

The `domain` must be an existing Scaleway DNS Zone. Please refer to the
[Scaleway Domains and DNS documentation](https://www.scaleway.com/en/docs/domains-and-dns/)
for more information. You may register an external domain by following
[this documentation](https://www.scaleway.com/en/docs/domains-and-dns/how-to/add-external-domain/).

#### Private DNS

When `network.controlPlaneLoadBalancer.private` is true, the DNS zone of the VPC
is configured instead. In this situation, you should omit the `domain` field.

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  network:
    controlPlaneDNS:
      name: my-cluster
    controlPlaneLoadBalancer:
      private: true # This MUST be set to true
    privateNetwork:
      enabled: true # This MUST be set to true
  # some fields were omitted...
```

The records will be created in the `${PRIVATE_NETWORK_ID}.${VPC_ID}.privatedns` zone.
You may list existing records inside this zone by using this command:

```bash
scw dns record list ${PRIVATE_NETWORK_ID}.${VPC_ID}.privatedns
```

> [!CAUTION]
> Make sure the chosen `name` does not conflict with **existing** or **future** records managed by Scaleway.

The cluster FQDN will be `${NAME}.${PRIVATE_NETWORK_ID}.internal`, where `${NAME}`
is the chosen `name`.

> [!CAUTION]
> Make sure your management cluster can resolve it by configuring the VPC managed DNS
> resolver (`169.254.169.254`) in your management cluster's DNS configuration.

For more information about private DNS, please refer to the [Understanding Scaleway DNS for VPC and Private Networks document](https://www.scaleway.com/en/docs/vpc/reference-content/dns).

### Load Balancer

When creating a `ScalewayCluster`, a "main" Load Balancer is always created.
It is also possible to specify "extra" Load Balancers to achieve regional redundancy.

#### Frontend API server port

The kube-apiserver Load Balancer's frontend port can be set at the cluster creation in the `Cluster` object.

Here is an example of a Load Balancer frontend port configuration:

```yaml
apiVersion: cluster.x-k8s.io/v1beta2
kind: Cluster
metadata:
  name: my-cluster
  namespace: default
spec:
  # ...
  clusterNetwork:
    apiServerPort: 443
  # ...
```

- The `apiServerPort` field specifies the port of the Load Balancer frontend that exposes the kube-apiserver(s).
  This field should not be changed after the creation of the cluster.

#### Main Load Balancer

The main Load Balancer is always created by default, it is not possible to disable it.

Here is an example of main Load Balancer configuration:

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  region: fr-par
  network:
    controlPlaneLoadBalancer:
      type: LB-S
      zone: fr-par-1
      ip: 42.42.42.42 # optional
      # private: true
      # privateIP: 172.16.42.42
  # some fields were omitted...
```

- The `type` field can be updated to migrate the Load Balancer to another type.
- The `zone` field specifies where the Load Balancer will be created. Must be in the same region
  as the `ScalewayCluster` region. This defaults to the first availability zone of the region.
  This field is immutable.
- The `ip` field specifies an existing Load Balancer Flexible IP to use when creating
  the Load Balancer. If not set, a new IP will be created. This field is immutable.
- The `private` field specifies if Load Balancers should have a public IP or not.
  This field can only be set to `true` when `network.privateNetwork.enabled` is also `true`.
- The `privateIP` field specifies an available IPAM IP to attach to the Load Balancer.

> [!CAUTION]
> When `private` is set to `true`, make sure your management cluster has network access
> to the Private Network where the workload cluster will be created.

#### Extra Load Balancers

To specify extra Load Balancers, it is required to also set the `network.controlPlaneDNS` field.

Here is an example that configures two extra Load Balancers in `nl-ams-2` and `nl-ams-3`.

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
spec:
  region: nl-ams
  network:
    controlPlaneLoadBalancer:
      type: LB-S
      zone: nl-ams-1
    controlPlaneExtraLoadBalancers:
      - type: LB-S
        zone: nl-ams-2
      - type: LB-S
        zone: nl-ams-3
        # ip: 42.42.42.42
        # privateIP: 172.16.42.42
    controlPlaneDNS:
      domain: subdomain.your-domain.com
      name: my-cluster
  # some fields were omitted...
```

> [!WARNING]
> You can freely add and remove extra Load Balancers, however, some requests to
> the workload cluster's API server may fail as the Load Balancers are reconfigured.

#### Allowed ranges (ACLs)

The workload cluster's API server is always exposed publicly through the Load Balancer(s).
To prevent unauthorized access to the API server, you may configure some allowed network ranges
in CIDR format. By default, when the `allowedRanges` is unset or set to an empty list (`[]`),
all network ranges are allowed.

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  network:
    controlPlaneLoadBalancer:
      allowedRanges:
        - 42.42.0.0/16
        - 1.1.1.1/32
  # some fields were omitted...
```

> [!NOTE]
> The public IPs of the nodes and Public Gateways will automatically be allowed.
> No additional configuration is required.

#### Additional ports

The `additionalPorts` field allows exposing additional ports on all the control plane Load Balancers (main and extra).
This is useful when a service running on the control-plane nodes needs to be reachable through the Load Balancer
on a port other than the kube-apiserver port.

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  network:
    controlPlaneLoadBalancer:
      additionalPorts:
        - port: 8443
          targetPort: 8443
        - port: 9443
          targetPort: 9443
  # some fields were omitted...
```

- The `port` field is the port exposed on the Load Balancer frontend.
- The `targetPort` field is the port on the control-plane nodes to which the traffic will be forwarded.
- A maximum of 10 additional ports can be configured.
- The same ACLs as the kube-apiserver frontend will be applied to each additional port's frontend.

### VPC

#### Private Network

To automatically attach the resources of the cluster to a Private Network, simply
set the `network.privateNetwork.enabled` field to true:

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  network:
    privateNetwork:
      enabled: true
      # id: 11111111-1111-1111-1111-111111111111
      # vpcID: 11111111-1111-1111-1111-111111111111
      # subnet: 192.168.0.0/22
  # some fields were omitted...
```

- The `id` field can be set to use an existing Private Network. If not set, the provider
  will create a new Private Network and manage it.
- The `vpcID` field can be set to tell the provider to create a new Private Network inside a
  specific VPC. If not set, Private Networks are created in the default VPC.
- The `subnet` field can be set to use a specific subnet. Make sure the subnet does not
  overlap with the subnet of another Private Network in the VPC.

#### Public Gateways

To create `ScalewayMachines` without a Public IP, your Private Network must contain
at least one Public Gateway that advertises its default route. You can configure one
manually or let the provider configure that for you:

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayCluster
metadata:
  name: my-cluster
  namespace: default
spec:
  region: fr-par
  network:
    privateNetwork:
      enabled: true
    publicGateways:
      - type: VPC-GW-S
        zone: fr-par-1
      - type: VPC-GW-S
        zone: fr-par-2
        # ip: 42.42.42.42
        # enableSMTP: true
      # Note: the Public Gateway product is currently not available in fr-par-3.
  # some fields were omitted...
```

The `ip` field can be set on the spec of a Public Gateway to use an existing Public IP.
If not set, a new IP will be created.

The `enableSMTP` field can be set on the spec of a Public Gateway to allow SMTP traffic
(ports 25, 465 and 587) to pass through it. This is required if your workloads send email
through the gateway. If not set, SMTP is disabled on newly created Public Gateways, and the
setting of existing Public Gateways is left unchanged.

> [!CAUTION]
> The `publicGateways` field is fully mutable, but changes should be avoided as much as possible.
>
> 🚫📶 Updating existing Public Gateways can lead to a loss of network on the nodes, be
> very careful when updating this field.
>
> 🚮 Updating a Public Gateway will lead to its re-creation, which will make its private IP change.
> The only changes that won't lead to a re-creation of the Public Gateway are a type upgrade
> (e.g. VPC-GW-S to VPC-GW-M) and a change of `enableSMTP`. Downgrading a Public Gateway is
> only possible through a re-creation.
>
> ⏳ Because the default routes are advertised via DHCP, the DHCP leases of the nodes must
> be renewed for changes to be propagated (~24 hours). You can reboot the nodes or
> trigger a rollout restart of the `kubeadmcontrolplanes`/`machinedeployments` to force the propagation.
