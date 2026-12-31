package v1alpha2

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

// ScalewayMachineFinalizer is the finalizer that prevents deletion of a ScalewayMachine.
const ScalewayMachineFinalizer = "scalewaymachine.infrastructure.cluster.x-k8s.io/sm-protection"

// ScalewayMachineReadyCondition reports if the ScalewayMachine is ready.
const ScalewayMachineReadyCondition = clusterv1.ReadyCondition

// ScalewayMachine's InstanceReady condition and corresponding reasons.
const (
	// ScalewayMachineInstanceReadyCondition indicates whether the Scaleway instance is ready.
	ScalewayMachineInstanceReadyCondition = "InstanceReady"

	// ScalewayMachineInstanceReadyReason surfaces when the Scaleway instance is ready.
	ScalewayMachineInstanceReadyReason = ReadyReason

	// ScalewayMachineInstanceReconciliationFailedReason surfaces when there is a failure in reconciling the Scaleway instance.
	ScalewayMachineInstanceReconciliationFailedReason = ReconciliationFailedReason
)

// ScalewayMachine's ElasticMetalReady condition and corresponding reasons.
const (
	// ScalewayMachineElasticMetalReadyCondition indicates whether the Elastic Metal server is ready.
	ScalewayMachineElasticMetalReadyCondition = "ElasticMetalReady"

	// ScalewayMachineElasticMetalReadyReason surfaces when the Elastic Metal server is ready.
	ScalewayMachineElasticMetalReadyReason = ReadyReason

	// ScalewayMachineElasticMetalReconciliationFailedReason surfaces when there is a failure in reconciling the Elastic Metal server.
	ScalewayMachineElasticMetalReconciliationFailedReason = ReconciliationFailedReason
)

// MachineType is the type of Scaleway machine.
// +kubebuilder:validation:Enum=instance;elastic-metal
type MachineType string

const (
	// MachineTypeInstance is a virtual machine managed by the Instance product.
	MachineTypeInstance MachineType = "instance"

	// MachineTypeElasticMetal is a bare metal server managed by the Elastic Metal product.
	MachineTypeElasticMetal MachineType = "elastic-metal"
)

// BillingMode is the billing mode of an Elastic Metal server.
// +kubebuilder:validation:Enum=hourly;monthly
type BillingMode string

const (
	// BillingModeHourly bills the Elastic Metal server per hour of use.
	BillingModeHourly BillingMode = "hourly"

	// BillingModeMonthly bills the Elastic Metal server with a monthly subscription.
	BillingModeMonthly BillingMode = "monthly"
)

// ScalewayMachineSpec defines the desired state of ScalewayMachine.
// The rule is set on the spec so that both ScalewayMachine and
// ScalewayMachineTemplate (spec.template.spec) enforce it.
// +kubebuilder:validation:XValidation:rule="(has(self.type) && self.type == 'elastic-metal') ? (has(self.elasticMetal) && !(has(self.image) || has(self.rootVolume) || has(self.additionalVolumes) || has(self.publicNetwork) || has(self.placementGroup) || has(self.securityGroup))) : (!has(self.elasticMetal) && has(self.image))",message="when type is elastic-metal, elasticMetal is required and instance-specific fields (image, rootVolume, additionalVolumes, publicNetwork, placementGroup, securityGroup) must not be set; otherwise image is required and elasticMetal must not be set"
type ScalewayMachineSpec struct {
	// providerID must match the provider ID as seen on the node object corresponding to this machine.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=512
	ProviderID string `json:"providerID,omitempty"`

	// type of Scaleway machine to create: "instance" (virtual machine) or
	// "elastic-metal" (bare metal server). Defaults to "instance".
	// +optional
	// +kubebuilder:default="instance"
	Type MachineType `json:"type,omitempty"`

	// commercialType of the machine: an Instance commercial type (e.g. PRO2-S)
	// or an Elastic Metal offer name (e.g. EM-A116X-SSD).
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=50
	CommercialType string `json:"commercialType,omitempty"`

	// image defines an image ID, Name or Label to use to create the instance.
	// Required and only supported when type is "instance": Elastic Metal servers
	// are installed from the OS catalog, see elasticMetal.os.
	// +optional
	Image Image `json:"image,omitempty,omitzero"`

	// elasticMetal holds the Elastic Metal specific configuration. It is required
	// when type is "elastic-metal", and must be empty otherwise.
	// +optional
	ElasticMetal ElasticMetalSpec `json:"elasticMetal,omitempty,omitzero"`

	// rootVolume defines the characteristics of the system (root) volume.
	// +optional
	RootVolume RootVolume `json:"rootVolume,omitempty,omitzero"`

	// additionalVolumes to be created and attached to the instance before it's first started.
	// These volumes are deleted during instance deletion.
	// +optional
	// +listType=atomic
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=15
	AdditionalVolumes []AdditionalVolume `json:"additionalVolumes,omitempty"`

	// publicNetwork allows attaching public IPs to the instance.
	// +optional
	PublicNetwork PublicNetwork `json:"publicNetwork,omitempty,omitzero"`

	// placementGroup allows attaching a Placement Group to the instance.
	// +optional
	PlacementGroup IDOrName `json:"placementGroup,omitempty,omitzero"`

	// securityGroup allows attaching a Security Group to the instance.
	// +optional
	SecurityGroup IDOrName `json:"securityGroup,omitempty,omitzero"`
}

// Image contains an ID, Name or Label to use to create the instance.
// +kubebuilder:validation:MinProperties=1
// +kubebuilder:validation:MaxProperties=1
type Image struct {
	IDOrName `json:",inline"`

	// label of the image (as defined in the marketplace).
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	Label string `json:"label,omitempty"`
}

// IDOrName contains an ID or Name of an existing Scaleway resource.
// +kubebuilder:validation:MinProperties=1
// +kubebuilder:validation:MaxProperties=1
type IDOrName struct {
	// id of the Scaleway resource.
	// +optional
	ID UUID `json:"id,omitempty"`

	// name of the Scaleway resource.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	Name string `json:"name,omitempty"`
}

// RootVolume defines the characteristics of the system (root) volume.
// +kubebuilder:validation:MinProperties=1
// +kubebuilder:validation:XValidation:rule="!has(self.iops) || has(self.type) && self.type == 'block'",message="iops can only be set for block volumes"
type RootVolume struct {
	// size of the root volume in GB. Defaults to 20 GB.
	// +optional
	// +kubebuilder:default=20
	// +kubebuilder:validation:Minimum=8
	// +kubebuilder:validation:Maximum=10000
	Size int64 `json:"size,omitempty"`

	// type of the root volume. Can be local or block. Note that not all types
	// of instances support local volumes.
	// +optional
	// +kubebuilder:default="block"
	// +kubebuilder:validation:Enum=local;block
	Type string `json:"type,omitempty"`

	// iops is the number of IOPS requested for the disk. This is only applicable for block volumes.
	// +optional
	// +kubebuilder:validation:Minimum=5000
	IOPS int64 `json:"iops,omitempty"`
}

// AdditionalVolume defines the characteristics of an additional volume.
// +kubebuilder:validation:MinProperties=1
// +kubebuilder:validation:XValidation:rule="!has(self.iops) || has(self.type) && self.type == 'block'",message="iops can only be set for block volumes"
type AdditionalVolume struct {
	// size of the volume in GB.
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10000
	Size int64 `json:"size,omitempty"`

	// type of the volume. Note that not all types of instances support local or
	// scratch volumes. Please refer to the Scaleway documentation for more details
	// on supported volume types per instance type.
	// +optional
	// +kubebuilder:default="block"
	// +kubebuilder:validation:Enum=local;block;scratch
	Type string `json:"type,omitempty"`

	// iops is the number of IOPS requested for the disk. This is only applicable for block volumes.
	// +optional
	// +kubebuilder:validation:Minimum=5000
	IOPS int64 `json:"iops,omitempty"`
}

// PublicNetwork allows enabling the attachment of public IPs to the instance.
// +kubebuilder:validation:MinProperties=1
type PublicNetwork struct {
	// enableIPv4 defines whether server should have an IPv4 created and attached.
	// +optional
	EnableIPv4 *bool `json:"enableIPv4,omitempty"`

	// enableIPv6 defines whether server should have an IPv6 created and attached.
	// +optional
	EnableIPv6 *bool `json:"enableIPv6,omitempty"`
}

// ElasticMetalSpec defines the desired state of an Elastic Metal server.
// +kubebuilder:validation:XValidation:rule="has(self.os) && (has(self.os.id) || (has(self.os.name) && has(self.os.version)))",message="os must define either an id, or a name and a version"
type ElasticMetalSpec struct {
	// billing defines the billing mode of the Elastic Metal server: hourly (minimum 24 hours)
	// or monthly (cheaper). Not all offers are available with both billing modes.
	// +optional
	// +kubebuilder:default="hourly"
	Billing BillingMode `json:"billing,omitempty"`

	// os to install on the Elastic Metal server, from the Elastic Metal OS catalog (Ubuntu only).
	// It must define either an id, or a name and a version (e.g. name: Ubuntu, version: "24.04").
	// +required
	OS ElasticMetalOS `json:"os,omitempty,omitzero"`

	// provisioning holds optional overrides of the node provisioning defaults, which installs the
	// Kubernetes prerequisites on first boot using cloud-init and the image-builder Ansible playbooks.
	// +optional
	// +kubebuilder:default={}
	Provisioning *ElasticMetalProvisioning `json:"provisioning,omitempty"`

	// sshKeyIDs of the Scaleway SSH keys (from IAM) authorized on the Elastic
	// Metal server. The Elastic Metal API requires at least one SSH key to
	// install a server.
	// +required
	// +listType=atomic
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=10
	SSHKeyIDs []UUID `json:"sshKeyIDs,omitempty"`
}

// ElasticMetalProvisioning defines the Kubernetes node provisioning of an Elastic Metal server.
// All fields are defaulted by the API server: only overridden fields need to be set.
type ElasticMetalProvisioning struct {
	// imageBuilderURLFormat is the URL format of the kubernetes-sigs/image-builder source archive,
	// with a %s placeholder for the imageBuilderTag. It must contain the images/capi/ansible playbooks.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=300
	// +kubebuilder:default="https://github.com/kubernetes-sigs/image-builder/archive/refs/tags/%s.tar.gz"
	ImageBuilderURLFormat string `json:"imageBuilderURLFormat,omitempty"`

	// imageBuilderTag is the kubernetes-sigs/image-builder git tag to download
	// the Ansible playbooks from. It must contain the images/capi/ansible
	// playbooks.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=20
	// +kubebuilder:default="v0.1.55"
	ImageBuilderTag string `json:"imageBuilderTag,omitempty"`

	// containerdServiceURLFormat is the format of the URL of the containerd
	// systemd unit file, with a %s placeholder for the containerdVersion.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=300
	// +kubebuilder:default="https://raw.githubusercontent.com/containerd/containerd/v%s/containerd.service"
	ContainerdServiceURLFormat string `json:"containerdServiceURLFormat,omitempty"`

	// containerdVersion to install, from the containerd GitHub releases.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=20
	// +kubebuilder:default="2.3.2"
	ContainerdVersion string `json:"containerdVersion,omitempty"`

	// runcVersion to install, from the runc GitHub releases.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=20
	// +kubebuilder:default="1.4.3"
	RuncVersion string `json:"runcVersion,omitempty"`

	// crictlVersion to install, from the cri-tools GitHub releases.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=20
	// +kubebuilder:default="1.36.0"
	CrictlVersion string `json:"crictlVersion,omitempty"`

	// extraPlaybookURL is the URL (http, https or file) of an additional Ansible playbook run as root
	// after the image-builder roles. It must target hosts: localhost with connection: local.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=300
	ExtraPlaybookURL string `json:"extraPlaybookURL,omitempty"`

	// rebootOnKernelUpgrade reboots the server at the end of the provisioning when a newer kernel
	// was installed, so that the node joins the cluster on it. The reboot takes several minutes.
	// +optional
	// +kubebuilder:default=true
	RebootOnKernelUpgrade *bool `json:"rebootOnKernelUpgrade,omitempty"`
}

// ElasticMetalOS defines the OS to install on an Elastic Metal server, from the
// Elastic Metal OS catalog. It must define either an id, or a name and a version.
// +kubebuilder:validation:MinProperties=1
type ElasticMetalOS struct {
	// id of the OS in the Elastic Metal catalog.
	// +optional
	ID UUID `json:"id,omitempty"`

	// name of the OS in the Elastic Metal catalog. Only Ubuntu is supported.
	// When set, version must also be set.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=100
	Name string `json:"name,omitempty"`

	// version of the OS (e.g. "24.04"). Required when the OS is referenced
	// by name.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=10
	Version string `json:"version,omitempty"`
}

// ScalewayMachineStatus defines the observed state of ScalewayMachine.
// +kubebuilder:validation:MinProperties=1
type ScalewayMachineStatus struct {
	// conditions represent the current state of the ScalewayMachine resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// The status of each condition is one of True, False, or Unknown.
	// +optional
	// +listType=map
	// +listMapKey=type
	// +kubebuilder:validation:MaxItems=32
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// initialization provides observations of the ScalewayMachine initialization process.
	// NOTE: Fields in this struct are part of the Cluster API contract and are used to orchestrate initial Machine provisioning.
	// +optional
	Initialization ScalewayMachineInitializationStatus `json:"initialization,omitempty,omitzero"`

	// addresses contains the associated addresses for the machine.
	// +optional
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=32
	Addresses []clusterv1.MachineAddress `json:"addresses,omitempty"`
}

// ScalewayMachineInitializationStatus provides observations of the ScalewayMachine initialization process.
// +kubebuilder:validation:MinProperties=1
type ScalewayMachineInitializationStatus struct {
	// provisioned is true when the infrastructure provider reports that the Machine's infrastructure is fully provisioned.
	// NOTE: this field is part of the Cluster API contract, and it is used to orchestrate initial Machine provisioning.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=scalewaymachines,scope=Namespaced,categories=cluster-api,shortName=sm
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="CommercialType",type="string",JSONPath=".spec.commercialType",description="Instance commercial type"
// +kubebuilder:printcolumn:name="ProviderID",type="string",JSONPath=".spec.providerID",description="Node provider ID"
// +kubebuilder:printcolumn:name="Provisioned",type="boolean",JSONPath=".status.initialization.provisioned",description="Provisioned is true when the machine infrastructure is fully provisioned"
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=`.status.conditions[?(@.type=="Ready")].status`,description="ScalewayMachine pass all readiness checks"

// ScalewayMachine is the Schema for the scalewaymachines API
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 63",message="name must be between 1 and 63 characters"
// +kubebuilder:validation:XValidation:rule="self.metadata.name.matches('^[a-z0-9]([-a-z0-9]*[a-z0-9])?$')",message="name must be a valid DNS label"
type ScalewayMachine struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ScalewayMachine
	// +required
	Spec ScalewayMachineSpec `json:"spec,omitzero"`

	// status defines the observed state of ScalewayMachine
	// +optional
	Status ScalewayMachineStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ScalewayMachineList contains a list of ScalewayMachine
type ScalewayMachineList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ScalewayMachine `json:"items"`
}

// GetConditions returns the list of conditions for an ScalewayMachine API object.
func (s *ScalewayMachine) GetConditions() []metav1.Condition {
	return s.Status.Conditions
}

// SetConditions will set the given conditions on an ScalewayMachine object.
func (s *ScalewayMachine) SetConditions(conditions []metav1.Condition) {
	s.Status.Conditions = conditions
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &ScalewayMachine{}, &ScalewayMachineList{})
		return nil
	})
}
