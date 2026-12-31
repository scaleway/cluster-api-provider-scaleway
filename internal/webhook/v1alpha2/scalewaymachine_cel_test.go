package v1alpha2

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
)

var _ = Describe("ScalewayMachine CEL validation", func() {
	var obj *infrav1.ScalewayMachine

	validImage := infrav1.Image{
		IDOrName: infrav1.IDOrName{
			Name: "scaleway-image",
		},
	}

	validElasticMetal := infrav1.ElasticMetalSpec{
		OS: infrav1.ElasticMetalOS{
			Name:    "Ubuntu",
			Version: "26.04",
		},
		SSHKeyIDs: []infrav1.UUID{"11111111-1111-1111-1111-111111111111"},
	}

	BeforeEach(func() {
		obj = &infrav1.ScalewayMachine{
			ObjectMeta: metav1.ObjectMeta{
				GenerateName: "cel-test-",
				Namespace:    "default",
			},
		}
	})

	Context("When creating a valid ScalewayMachine", func() {
		It("Should accept an instance machine without type", func() {
			obj.Spec.CommercialType = "DEV1-S"
			obj.Spec.Image = validImage

			Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		})

		It("Should accept an instance machine with type instance", func() {
			obj.Spec.Type = infrav1.MachineTypeInstance
			obj.Spec.CommercialType = "DEV1-S"
			obj.Spec.Image = validImage

			Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		})

		It("Should accept an elastic-metal machine", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.ElasticMetal = validElasticMetal

			Expect(k8sClient.Create(ctx, obj)).To(Succeed())

			// provisioning is not set: it defaults to an empty object, whose
			// fields are then all defaulted by the API server.
			created := &infrav1.ScalewayMachine{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: obj.Name, Namespace: obj.Namespace}, created)).To(Succeed())
			Expect(created.Spec.ElasticMetal.Provisioning).To(Equal(&infrav1.ElasticMetalProvisioning{
				ImageBuilderURLFormat:      "https://github.com/kubernetes-sigs/image-builder/archive/refs/tags/%s.tar.gz",
				ImageBuilderTag:            "v0.1.55",
				ContainerdServiceURLFormat: "https://raw.githubusercontent.com/containerd/containerd/v%s/containerd.service",
				ContainerdVersion:          "2.3.2",
				RuncVersion:                "1.4.3",
				CrictlVersion:              "1.36.0",
				RebootOnKernelUpgrade:      new(true),
			}))
		})

		It("Should accept an elastic-metal machine with a monthly billing and an OS ID", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.ElasticMetal = infrav1.ElasticMetalSpec{
				Billing: infrav1.BillingModeMonthly,
				OS: infrav1.ElasticMetalOS{
					ID: "11111111-1111-1111-1111-111111111111",
				},
				SSHKeyIDs: validElasticMetal.SSHKeyIDs,
			}

			Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		})

		It("Should accept an elastic-metal machine with provisioning overrides", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.ElasticMetal = infrav1.ElasticMetalSpec{
				OS: infrav1.ElasticMetalOS{
					Name:    "Ubuntu",
					Version: "26.04",
				},
				SSHKeyIDs: validElasticMetal.SSHKeyIDs,
				Provisioning: &infrav1.ElasticMetalProvisioning{
					ImageBuilderTag:       "v0.1.54",
					RebootOnKernelUpgrade: new(false),
				},
			}

			Expect(k8sClient.Create(ctx, obj)).To(Succeed())

			// The fields of provisioning are defaulted by the API server:
			// only the overridden imageBuilderTag and rebootOnKernelUpgrade
			// keep their values.
			created := &infrav1.ScalewayMachine{}
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: obj.Name, Namespace: obj.Namespace}, created)).To(Succeed())
			Expect(created.Spec.ElasticMetal.Provisioning).To(Equal(&infrav1.ElasticMetalProvisioning{
				ImageBuilderURLFormat:      "https://github.com/kubernetes-sigs/image-builder/archive/refs/tags/%s.tar.gz",
				ImageBuilderTag:            "v0.1.54",
				ContainerdServiceURLFormat: "https://raw.githubusercontent.com/containerd/containerd/v%s/containerd.service",
				ContainerdVersion:          "2.3.2",
				RuncVersion:                "1.4.3",
				CrictlVersion:              "1.36.0",
				RebootOnKernelUpgrade:      new(false),
			}))
		})
	})

	Context("When creating an invalid ScalewayMachine", func() {
		It("Should reject an instance machine without image", func() {
			obj.Spec.CommercialType = "DEV1-S"

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an instance machine with an elasticMetal configuration", func() {
			obj.Spec.CommercialType = "DEV1-S"
			obj.Spec.Image = validImage
			obj.Spec.ElasticMetal = validElasticMetal

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an elastic-metal machine without an elasticMetal configuration", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an elastic-metal machine without sshKeyIDs", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.ElasticMetal = infrav1.ElasticMetalSpec{
				OS: infrav1.ElasticMetalOS{
					Name:    "Ubuntu",
					Version: "26.04",
				},
			}

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an elastic-metal machine with an empty sshKeyIDs list", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.ElasticMetal = infrav1.ElasticMetalSpec{
				OS: infrav1.ElasticMetalOS{
					Name:    "Ubuntu",
					Version: "26.04",
				},
				SSHKeyIDs: []infrav1.UUID{},
			}

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an elastic-metal machine with instance-specific fields", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.Image = validImage
			obj.Spec.ElasticMetal = validElasticMetal

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an elastic-metal machine with an OS without version", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.ElasticMetal = infrav1.ElasticMetalSpec{
				OS: infrav1.ElasticMetalOS{
					Name: "Ubuntu",
				},
				SSHKeyIDs: validElasticMetal.SSHKeyIDs,
			}

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an elastic-metal machine with an invalid billing mode", func() {
			obj.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.ElasticMetal = infrav1.ElasticMetalSpec{
				Billing: "yearly",
				OS: infrav1.ElasticMetalOS{
					Name:    "Ubuntu",
					Version: "26.04",
				},
				SSHKeyIDs: validElasticMetal.SSHKeyIDs,
			}

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})
	})
})

var _ = Describe("ScalewayMachineTemplate CEL validation", func() {
	var obj *infrav1.ScalewayMachineTemplate

	validImage := infrav1.Image{
		IDOrName: infrav1.IDOrName{
			Name: "scaleway-image",
		},
	}

	validElasticMetal := infrav1.ElasticMetalSpec{
		OS: infrav1.ElasticMetalOS{
			Name:    "Ubuntu",
			Version: "26.04",
		},
		SSHKeyIDs: []infrav1.UUID{"11111111-1111-1111-1111-111111111111"},
	}

	BeforeEach(func() {
		obj = &infrav1.ScalewayMachineTemplate{
			ObjectMeta: metav1.ObjectMeta{
				GenerateName: "cel-test-",
				Namespace:    "default",
			},
		}
	})

	Context("When creating a valid ScalewayMachineTemplate", func() {
		It("Should accept an instance template", func() {
			obj.Spec.Template.Spec.CommercialType = "DEV1-S"
			obj.Spec.Template.Spec.Image = validImage

			Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		})

		It("Should accept an elastic-metal template", func() {
			obj.Spec.Template.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.Template.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.Template.Spec.ElasticMetal = validElasticMetal

			Expect(k8sClient.Create(ctx, obj)).To(Succeed())
		})
	})

	Context("When creating an invalid ScalewayMachineTemplate", func() {
		It("Should reject an instance template without image", func() {
			obj.Spec.Template.Spec.CommercialType = "DEV1-S"

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an elastic-metal template without an elasticMetal configuration", func() {
			obj.Spec.Template.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.Template.Spec.CommercialType = "EM-A116X-SSD"

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})

		It("Should reject an elastic-metal template with an image", func() {
			obj.Spec.Template.Spec.Type = infrav1.MachineTypeElasticMetal
			obj.Spec.Template.Spec.CommercialType = "EM-A116X-SSD"
			obj.Spec.Template.Spec.ElasticMetal = validElasticMetal
			obj.Spec.Template.Spec.Image = validImage

			Expect(k8sClient.Create(ctx, obj)).ToNot(Succeed())
		})
	})
})
