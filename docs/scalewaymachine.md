# ScalewayMachine

The `ScalewayMachine` resource provisions the necessary Scaleway infrastructure
to make a Kubernetes node of your workload cluster work. This includes
an [Instance server](https://www.scaleway.com/en/virtual-instances/) or an
[Elastic Metal server](https://www.scaleway.com/en/bare-metal/).

This document describes the various configuration options you can set to enable or disable
important features on a `ScalewayMachine`.

The infrastructure resources for the `ScalewayMachine` will be created in a
Scaleway availability zone that is based on the associated `Machine`'s `failureDomain`.

You will usually never create a `ScalewayMachine` directly, `ScalewayMachineTemplate` should be used instead:

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayMachineTemplate
metadata:
  name: my-machine-template
  namespace: default
spec:
  template:
    spec: # Put your ScalewayMachine spec here:
      image:
        name: cluster-api-rockylinux-9-v1.36.1
      commercialType: DEV1-S
      rootVolume:
        type: block
```

## Commercial Type

The `commercialType` field can be any Scaleway Instance commercial type, as long as
it's available in the selected availability zone. This field is required and
cannot be updated later. For a list of available commercial types, you may refer
to the following pages:

- [Scaleway Instances datasheet](https://www.scaleway.com/en/docs/instances/reference-content/instances-datasheet/)
- [Choosing the right GPU Instance type](https://www.scaleway.com/en/docs/gpu/reference-content/choosing-gpu-instance-type/)

> [!WARNING]
>
> - The price of Scaleway Instances is based on commercial type AND availability zone.
> - Some commercial types may not be available in all availability zones.

## Image

An Instance image will be used to provision the Instance servers. This image must
exist and be compatible with the chosen Instance commercial type (e.g. same CPU architecture).
It must also be available in the availability zone of the server.

The `image` field must contain one of the following:

- An image ID:

  ```yaml
  apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
  kind: ScalewayMachine
  metadata:
    name: my-machine
    namespace: default
  spec:
    image:
      id: 11111111-1111-1111-1111-111111111111
    # some fields were omitted...
  ```

- An image name:

  ```yaml
  apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
  kind: ScalewayMachine
  metadata:
    name: my-machine
    namespace: default
  spec:
    image:
      name: cluster-api-rockylinux-9-v1.36.1
    # some fields were omitted...
  ```

  Make sure this image exists in the zones where you plan to deploy your nodes.
  You can list images by name with this command:

  ```bash
  scw instance image list name=${IMAGE_NAME} zone=${SCW_ZONE}
  ```

- An image [Marketplace label](https://www.scaleway.com/en/developers/api/marketplace/):

  ```yaml
  apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
  kind: ScalewayMachine
  metadata:
    name: my-machine
    namespace: default
  spec:
    image:
      label: ubuntu_jammy
    # some fields were omitted...
  ```

To build your own image, you can use the [Kubernetes image-builder project](https://image-builder.sigs.k8s.io/capi/quickstart).

## Volumes management

### Root Volume

During machine creation, a root volume will be provisioned based on the chosen image.

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayMachine
metadata:
  name: my-machine
  namespace: default
spec:
  rootVolume:
    size: 20
    type: block # can be block or local
    iops: 15000 # can be 5000 or 15000
  # some fields were omitted...
```

The default size of the root volume is 20 GB, this corresponds to the `rootVolume.size`
field set to `20`. You should adjust this value depending on the expected disk space usage.

The `type` field defaults to `block`, which uses the Scaleway Block Storage (SBS) product
to provision a root volume. This field can be set to `local` to use Instance SSD
Local Storage (`l_ssd`), note however that not all commercial types support local storage.

> [!TIP]
> The type of the root volume MUST match the type of Instance image you specified in
> the `image` field of the `ScalewayMachine` spec. For example, if your image is
> based on an SBS Snapshot, you can't use a `local` root volume.

The `iops` field is only applicable for `block` root volumes. By default, `block`
volumes will have 5000 IOPS. Currently, only `5000` and `15000` IOPS are supported.

For GPU Instances that support [scratch storage](https://www.scaleway.com/en/docs/gpu/how-to/use-scratch-storage-h100-instances/),
an additional scratch volume is automatically created and attached to the Instance.

### Additional Volumes

Additional volumes can be created and attached to the Instance before it is first started.
These volumes are automatically deleted when the Instance is deleted.

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayMachine
metadata:
  name: my-machine
  namespace: default
spec:
  additionalVolumes:
    - size: 100
      type: block # can be block, local, or scratch
      iops: 15000 # can be 5000 or 15000; only applicable for block volumes
  # some fields were omitted...
```

The `additionalVolumes` field accepts a list of up to 15 volumes. Each volume supports the following fields:

- `size`: size of the volume in GB (1–10000). Required for `block` and `local` volumes.
- `type`: type of the volume. Defaults to `block`. Supported values:
  - `block`: uses Scaleway Block Storage (SBS).
  - `local`: uses Instance SSD Local Storage (`l_ssd`). Not all commercial types support local volumes.
  - `scratch`: uses NVMe scratch storage. Available as a paid option on some CPU Instance types.
    For GPU Instances, scratch storage is free and automatically attached — you do not need to add it here.
- `iops`: number of IOPS for `block` volumes. Cannot be set for `local` or `scratch` volumes.
  Currently, only `5000` and `15000` IOPS are supported.

> [!WARNING]
> The [Scaleway Block CSI driver](https://github.com/scaleway/scaleway-csi) is not
> supported when `additionalVolumes` contains `block` or `local` volumes. The CSI driver
> calculates `maxVolumesPerNode` assuming only one system volume is attached, so additional
> block or local volumes will cause it to miscalculate the available attachment slots,
> which may result in failed or incorrect volume scheduling. `scratch` volumes are correctly
> taken into account and do not cause this issue.

## Public Network

The `publicNetwork` field defines if an IPv4 and/or IPv6 should be created and attached
during the Instance server creation.

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayMachine
metadata:
  name: my-machine
  namespace: default
spec:
  publicNetwork:
    enableIPv4: true
    enableIPv6: true
  # some fields were omitted...
```

By default, no IPv6 is created unless `publicNetwork.enableIPv6` is set to `true`.

The default behavior for IPv4 creation depends on the configuration of a
Private Network (`network.privateNetwork.enabled`) in the `ScalewayCluster`.

- If `network.privateNetwork.enabled` is `false` or not set, a public IPv4 will **always**
  be created, even if `publicNetwork.enableIPv4` is set to `false`. This is to prevent
  the creation of a node that can't access the control-plane Load Balancer.
- If `network.privateNetwork.enabled` is `true`, no public IPv4 is created, unless
  `publicNetwork.enableIPv4` is also set to `true`. If you do not enable public IPv4
  connectivity, make sure a Public Gateway advertises its default route in the
  Private Network as nodes will not be able to access the control-plane Load Balancer
  without public connectivity.

## Placement Group

It is possible to attach an existing placement group to the Instance server that will be created.

> [!WARNING]
> A placement group can be attached to at most 20 Instance servers.

Placement groups allow you to define if you want certain Instances to run on
different physical hypervisors for maximum availability or as physically close
together as possible for minimum latency. For more information about placement
groups, please refer to the [Scaleway documentation](https://www.scaleway.com/en/docs/instances/how-to/use-placement-groups/).

The `placementGroup` field must contain one of the following:

- A placement group ID:

  ```yaml
  apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
  kind: ScalewayMachine
  metadata:
    name: my-machine
    namespace: default
  spec:
    placementGroup:
      id: 11111111-1111-1111-1111-111111111111
    # some fields were omitted...
  ```

- A placement group name:

  ```yaml
  apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
  kind: ScalewayMachine
  metadata:
    name: my-machine
    namespace: default
  spec:
    placementGroup:
      name: my-placement-group
    # some fields were omitted...
  ```

  Make sure this placement group exists in the zones where you plan to deploy your nodes.
  You can list placement groups by name with this command:

  ```bash
  scw instance placement-group list name=${PLACEMENT_GROUP_NAME} zone=${SCW_ZONE}
  ```

## Security Group

It is possible to attach an existing security group to the Instance server that will be created.

Security groups act as firewalls, filtering public internet traffic on your Instances.
They can be stateful or stateless, and allow you to create rules to drop or allow traffic
to and from your Instance. For more information about security groups, please refer
to the [Scaleway documentation](https://www.scaleway.com/en/docs/instances/how-to/use-security-groups/).

The `securityGroup` field must contain one of the following:

- A security group ID:

  ```yaml
  apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
  kind: ScalewayMachine
  metadata:
    name: my-machine
    namespace: default
  spec:
    securityGroup:
      id: 11111111-1111-1111-1111-111111111111
    # some fields were omitted...
  ```

- A security group name:

  ```yaml
  apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
  kind: ScalewayMachine
  metadata:
    name: my-machine
    namespace: default
  spec:
    securityGroup:
      name: my-security-group
    # some fields were omitted...
  ```

  Make sure this security group exists in the zones where you plan to deploy your nodes.
  You can list security groups by name with this command:

  ```bash
  scw instance security-group list name=${SECURITY_GROUP_NAME} zone=${SCW_ZONE}
  ```

## Elastic Metal

The `type` field defines the kind of Scaleway machine to create: `instance`
(the default) or `elastic-metal`. Elastic Metal machines are provisioned as
[Elastic Metal servers](https://www.scaleway.com/en/docs/elastic-metal/).
Here is an example template for an Elastic
Metal worker, to use in a `MachineDeployment`:

```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha2
kind: ScalewayMachineTemplate
metadata:
  name: my-em-worker-template
  namespace: default
spec:
  template:
    spec:
      type: elastic-metal
      commercialType: EM-A116X-SSD
      elasticMetal:
        billing: hourly
        os:
          name: Ubuntu
          version: "26.04"
```

> [!NOTE]
> Elastic Metal machines are only supported by the `v1alpha2` API: the
> deprecated `v1alpha1` API has no `type` and `elasticMetal` fields. When an
> Elastic Metal `ScalewayMachine` or `ScalewayMachineTemplate` is read through
> `v1alpha1`, these fields are kept in the `cluster.x-k8s.io/conversion-data`
> annotation, so that they are not lost when the object is written back.

When `type` is `elastic-metal`:

- `commercialType` must be an Elastic Metal offer name (e.g. `EM-A116X-SSD`),
  available in the selected availability zone: the offer must have
  subscription stock for the selected billing mode in that zone.
- `elasticMetal.os` defines the OS to install from the Elastic Metal OS
  catalog. Only Ubuntu is supported: Elastic Metal servers are
  installed from a plain OS image, and the provider installs the Kubernetes
  prerequisites (kernel modules, sysctls, containerd, crictl, kubeadm, kubelet,
  kubectl) automatically via cloud-init before the node joins the cluster. The
  OS must define either an `id`, or a `name` and a `version`.
- `elasticMetal.sshKeyIDs` (required) lists the IDs of the Scaleway SSH keys
  (from IAM) authorized on the server. The Elastic Metal API requires at
  least one SSH key to install a server.
- `elasticMetal.billing` and `elasticMetal.provisioning` are described below.
- Instance-specific fields (`image`, `rootVolume`, `additionalVolumes`,
  `publicNetwork`, `placementGroup`, `securityGroup`) must not be set: Elastic
  Metal servers have their own disks and public IPs, which cannot be customized
  through `ScalewayMachine`.

> [!NOTE]
> An Elastic Metal `ScalewayMachine` can be in a different region than its
> `ScalewayCluster` when the cluster has no Private Network
> (`network.privateNetwork.enabled` unset or false): for example, a control
> plane made of Instances in `fr-par-1` with Elastic Metal workers in another
> region. The machines then use public connectivity only. Instance machines
> can also be in a different region in that case. When the cluster has a
> Private Network, all machines — Instances and Elastic Metal — must be in
> the region of the cluster (see [Private Network](#private-network) below).

### Node provisioning

Elastic Metal OS catalog images are plain: they do not ship with the
Kubernetes prerequisites installed. There is no pre-baked CAPI image and no
fallback path: the node is provisioned entirely through cloud-init at server
delivery.

The server is created **without** user data, and the cloud-init user data is
set right after creation, via a server update: the OS installation that runs
at delivery consumes the latest stored user data. The user data is a single
merged `#cloud-config` document, composed of two parts:

1. A provisioning part: the cloud-init `ansible` module runs a wrapper
   playbook written on the server
   (`/var/lib/ansible/elastic-metal-node.yml`). This playbook downloads a
   pinned release tarball of the
   [kubernetes-sigs/image-builder](https://github.com/kubernetes-sigs/image-builder)
   project (default `v0.1.55`) and runs its `node`, `containerd` and
   `kubernetes` Ansible roles with the required variables, including the
   ones usually injected by Packer (e.g. `packer_builder_type`,
   `pause_image`, `containerd_additional_settings`).
2. The CAPI bootstrap data of the Machine. It must be a cloud-init
   cloud-config, as produced by the kubeadm bootstrap provider (possibly
   Jinja-templated by CABPK): any other bootstrap data format is a hard
   error. Bootstrap Jinja datasource references are rendered by the provider
   to the concrete values of the server before the user data is set:
   `ds.meta_data.zone` to the server zone, `ds.meta_data.id` to the server
   ID and `ds.meta_data.hostname` to the machine name. References that
   cannot be rendered are hard errors.

The Elastic Metal API limits the user data to 16 KiB (16384 bytes), and
validates it as a plain cloud-config: the user data itself cannot be
compressed.

The user data is also composed and validated before the server is ordered,
with placeholders for the server ID and the VLAN ID (only known once the
server is created and attached): no server is created, and billed, when the
bootstrap data is not supported or when the user data does not fit in the
limit (with a 64-byte margin, as the compressed size may slightly differ
with the real IDs).

The `ansible` module runs before the bootstrap part, per the default
cloud-init module ordering: the node is fully provisioned before its
bootstrap data (e.g. the `kubeadm join` command) runs. The roles install:

- the `node` role: kernel modules (`overlay`, `br_netfilter`), sysctls, swap
  disabled, node packages (socat, conntrack, chrony, ...),
- the `containerd` role: containerd and runc from their GitHub releases,
  configured with the systemd cgroup driver,
- the `kubernetes` role: kubelet, kubeadm and kubectl from the `pkgs.k8s.io`
  apt repository, pinned to the `Machine` Kubernetes version, and the
  Kubernetes control plane images pre-pulled.

The image-builder roles specific to Packer image builds (notably `sysprep`)
are not run: they would truncate the machine-id and remove the cloud-init
state on the live server.

The defaults are applied by the API server: every field of
`elasticMetal.provisioning` is optional, and the ones you do not set are
defaulted, so only overrides need to be written. The URLs of the downloads
are formats with a `%s` placeholder for the version, and can be overridden
too, e.g. to serve the tarballs from a mirror:

```yaml
elasticMetal:
  provisioning:
    imageBuilderURLFormat: https://mirror.example.com/image-builder/%s.tar.gz
    imageBuilderTag: v0.1.55
    containerdVersion: "2.3.2"
    runcVersion: "1.4.3"
    crictlVersion: "1.36.0"
```

An additional Ansible playbook can be run on the node after the
image-builder roles, e.g. to install node-specific components (drivers,
agents, kernel tuning) beyond the Kubernetes prerequisites, with
`extraPlaybookURL`:

```yaml
elasticMetal:
  provisioning:
    extraPlaybookURL: https://example.com/my-node-setup.yml
```

The playbook (YAML) is downloaded with `ansible.builtin.get_url` (http,
https and file URLs) and executed with `ansible-playbook`: it must be
written for `hosts: localhost` with `connection: local`, and runs as
root like the provisioning playbook itself. It runs after the Kubernetes
prerequisites are installed and before the bootstrap data (e.g. the
`kubeadm join` command), so the node is fully customized before it joins
the cluster.

The image-builder `node` role depends on its `setup` role performs 
a`apt dist-upgrade`: the provisioning may install a newer kernel than the one
the server booted on. By default, the provider then reboots the server at the
end of the provisioning, before the bootstrap data (e.g. `kubeadm join`)
Disable it with
`rebootOnKernelUpgrade`, e.g. to save time on short-lived clusters:

```yaml
elasticMetal:
  provisioning:
    rebootOnKernelUpgrade: false
```

> [!NOTE]
> Node provisioning requires a recent cloud-init (24.1+) on the OS image,
> as it uses the cloud-init `ansible` module. The Ubuntu images of the
> Elastic Metal OS catalog satisfy this requirement.

### Private Network

Elastic Metal machines are automatically attached to the Private Network of
the cluster when `network.privateNetwork.enabled` is set to `true` in the
`ScalewayCluster`, like Instance machines.

On Elastic Metal server private network uses tagged VLAN on its public network
interface .
So the provider:

- enables the Private Network option of the server,
- attaches the server to the Private Network before its OS installation,
- extends the provisioning Ansible playbook (see
  [Node provisioning](#node-provisioning)) with tasks that, before the
  image-builder `kubernetes` role, configure the VLAN interface with netplan
  (`/etc/netplan/51-private-network.yaml`, IPv4 over DHCP), wait for the
  private IPv4 assigned by the DHCP server of the Private Network, and make
  kubelet advertise it as node IP: the `kubernetes` role writes
  `KUBELET_EXTRA_ARGS=--node-ip=...` in `/etc/default/kubelet`. The private IP
  is only assigned at boot, so it is discovered at runtime. If these tasks
  fail, the bootstrap commands (e.g. `kubeadm join`) do not run: the node
  never joins the cluster with its public IP as internal IP.

The netplan configuration and the kubelet node IP persist across reboots,
e.g. the reboot on an upgraded kernel at the end of the provisioning: the
private IP is reserved for the server in IPAM. The VLAN interface declares
`169.254.42.42` and `fd00:42::42` (the Instance metadata service, routed
through the VLAN by the Private Network DHCP server and IPv6 router
advertisements) unreachable: otherwise, cloud-init would query it
instead of the Elastic Metal metadata service after a reboot, and wait about
15 minutes before giving up without running its stages.

The node then joins the cluster with its private IP as internal IP, like
Instance machines attached to a Private Network.

> [!NOTE]
> A Private Network spans a single region: an Elastic Metal machine of a
> cluster with a Private Network must be in the region of the cluster, and the
> associated `Machine`'s `failureDomain` must be a zone of that region. The
> admission webhook rejects such `ScalewayMachine` creations outside the
> cluster region, and the zone is validated again at reconciliation time.

### Billing mode

The `elasticMetal.billing` field defines how the Elastic Metal server is
billed:

- `hourly` (default): the server is billed per hour of use, with a 24-hour
  minimum.
- `monthly`: the server is billed with a monthly subscription, which is
  cheaper for long-running servers.

Note that not all offers are available with both billing modes: the offer
matching `commercialType` and `billing` must have subscription stock in the
machine's availability zone.

### Availability zones

Elastic Metal is not available in all the zones where Instances are. At the
time of writing, it is available in `fr-par-1`, `fr-par-2`, `nl-ams-1`,
`nl-ams-2`, `pl-waw-2` and `pl-waw-3`. The `failureDomain` of the `Machine` of
an Elastic Metal machine must be one of these zones: the zone is validated at
reconciliation time, and the machine is not created in other zones.

When the `Machine` has no `failureDomain`, the machine defaults to the first
zone of the cluster region served by the product of its type: the first
Instance zone (`fr-par-1` in `fr-par`), or the first Elastic Metal zone
(`pl-waw-2` in `pl-waw`, where Elastic Metal is not available in `pl-waw-1`).
When the product is not available in the region at all, the machine fails zone
validation at reconciliation time.

The failure domains of a `ScalewayCluster` default to all the Instance zones
of its region. When the control plane runs on Elastic Metal, set
`spec.failureDomains` of the `ScalewayCluster` to Elastic Metal zones, so
that the `KubeadmControlPlane` does not place control-plane machines in
zones without Elastic Metal. When the cluster has no Private Network, these
zones can be in any region.

### Lifecycle

The provider creates the Elastic Metal server without an OS, and installs
the OS once the server is delivered: the cloud-init user data references the
ID of the server and, when the cluster has a Private Network, the VLAN ID of
its Private Network attachment, which are only known by then. The OS
installation is only requested once the user data is set, so that the
installation never runs without it.

> [!WARNING]
> Unlike Instances, Elastic Metal servers take some time to be delivered and
> installed (typically 10 to 30 minutes, plus the OS installation). The
> `ScalewayMachine` stays in a non-provisioned state until the server is
> delivered, its OS is installed, and the server is ready.

### Block Storage

Scaleway Block Storage volumes can only be attached to Instances: they are not
supported on Elastic Metal servers. The node plugin of the
[Scaleway Block Storage CSI driver](https://github.com/scaleway/scaleway-csi)
cannot run on Elastic Metal nodes either: it reads the node ID and zone from
the Instance metadata at startup, and fails without them. The CSI driver has
no option to mark a node as not supporting block volumes: keep its node
plugin off the Elastic Metal nodes instead.

The Elastic Metal cluster templates label the Elastic Metal machines with
`scaleway.node.cluster.x-k8s.io/machine-type: elastic-metal`, in the
`metadata` of the `MachineDeployment` (and `KubeadmControlPlane`) machine
template. Cluster API propagates labels of the `node.cluster.x-k8s.io` domain
from the `Machine` to its `Node`. When you write your own manifests, add the
label the same way:

```yaml
apiVersion: cluster.x-k8s.io/v1beta2
kind: MachineDeployment
spec:
  template:
    metadata:
      labels:
        scaleway.node.cluster.x-k8s.io/machine-type: elastic-metal
```

Then exclude these nodes from the node plugin, with the `node.affinity` value
of the [`scaleway-csi` Helm chart](https://github.com/scaleway/helm-charts/tree/master/charts/scaleway-csi):

```yaml
node:
  affinity:
    nodeAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        nodeSelectorTerms:
          - matchExpressions:
              - key: scaleway.node.cluster.x-k8s.io/machine-type
                operator: NotIn
                values: ["elastic-metal"]
```

`NotIn` also matches the nodes without the label, so the node plugin keeps
running on the Instance nodes.

The volumes provisioned by the CSI driver are bound to the zone topology of
the driver (`topology.csi.scaleway.com/zone`), which is only published on the
nodes running its node plugin: pods using these volumes are not scheduled on
Elastic Metal nodes. To keep pods that need new volumes off the Elastic Metal
nodes as well, give them a node affinity excluding the label.

> [!NOTE]
> Do not use labels with the `k8s.scaleway.com/` prefix to identify machine
> types: the Scaleway cloud-controller-manager synchronizes these labels with
> the server tags on Instance nodes, and removes the ones without a matching
> tag.

### Troubleshooting

- `SSH key is unknown` at server creation: one of the IAM SSH keys used to
  install the server is stale. Re-register the SSH key in IAM, or set
  `elasticMetal.sshKeyIDs` to valid key IDs, and retry.
- `failed to validate user data before creating the server`: the bootstrap
  data is not supported (e.g. non-cloud-config bootstrap data, or a
  datasource reference that cannot be rendered), or the user data does not
  fit in the 16 KiB Elastic Metal limit. No server is ordered: fix the
  bootstrap configuration (e.g. remove large additional files).
- Other user data validation errors surface when the user data is set, right
  before the OS installation: the Elastic Metal API rejects invalid user data
  (`cloud-init configuration is not valid`, or `UserData: greater than max`).
- `OS installation of Elastic Metal server ... failed`: the installation is
  not retried. Delete the `Machine` (and its `ScalewayMachine`) so that a new
  server is ordered.
- `zone ... is not served by the product API`: Elastic Metal is not
  available in the zone of the `Machine` (see
  [Availability zones](#availability-zones)).
- `did not find Elastic Metal offer ... with ... billing`: the offer has no
  subscription stock for this billing mode in the machine's zone. Pick
  another offer, billing mode or zone.
- The Elastic Metal specs (`commercialType`, `elasticMetal.os`,
  `elasticMetal.billing`, ...) are immutable once the server is created.
  To change them, delete the `Machine` (and its `ScalewayMachine`), or roll
  out a new `ScalewayMachineTemplate`.

> [!NOTE]
> Cluster templates using Elastic Metal are available in
> `templates/cluster-template-elastic-metal.yaml` (Elastic Metal control
> plane and workers) and `templates/cluster-template-instance-em.yaml`
> (Instance control plane with Elastic Metal workers).
