package v1alpha2

import (
	"context"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
)

var _ = Describe("ScalewayMachine Webhook", func() {
	var (
		obj       *infrav1.ScalewayMachine
		oldObj    *infrav1.ScalewayMachine
		validator ScalewayMachineValidator
	)

	BeforeEach(func() {
		obj = &infrav1.ScalewayMachine{}
		oldObj = &infrav1.ScalewayMachine{}
		validator = ScalewayMachineValidator{}
		Expect(validator).NotTo(BeNil(), "Expected validator to be initialized")
		Expect(oldObj).NotTo(BeNil(), "Expected oldObj to be initialized")
		Expect(obj).NotTo(BeNil(), "Expected obj to be initialized")
	})

	Context("When creating or updating ScalewayMachine under Validating Webhook", func() {
		It("Should validate updates correctly", func() {
			By("simulating a valid update scenario")
			obj.Spec.ProviderID = "scaleway://hello"
			Expect(validator.ValidateUpdate(ctx, oldObj, obj)).To(BeNil())
		})
	})
	Context("When creating or updating ScalewayMachine under Validating Webhook", func() {
		It("Should reject updates correctly", func() {
			By("simulating a bad update scenario")
			oldObj.Spec.ProviderID = "test"
			obj.Spec.ProviderID = "scaleway://hello"
			_, err := validator.ValidateUpdate(ctx, oldObj, obj)
			Expect(err).To(HaveOccurred())
		})
	})
})

func TestValidatePrivateNetworkRegion(t *testing.T) {
	t.Parallel()

	s := runtime.NewScheme()
	if err := scheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := clusterv1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := infrav1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}

	machineOwnerRef := metav1.OwnerReference{
		APIVersion: clusterv1.GroupVersion.String(),
		Kind:       "Machine",
		Name:       "machine",
		UID:        "00000000-0000-0000-0000-000000000001",
	}

	tests := []struct {
		name    string
		objects []runtime.Object
		machine func(*infrav1.ScalewayMachine)
		wantErr bool
	}{
		{
			name: "private network enabled and machine outside the cluster region",
			objects: []runtime.Object{
				machineOwner("nl-ams-2"),
				clusterOwner(),
				scalewayClusterOwner(true),
			},
			machine: func(m *infrav1.ScalewayMachine) {
				m.OwnerReferences = []metav1.OwnerReference{machineOwnerRef}
			},
			wantErr: true,
		},
		{
			name: "private network enabled and machine in the cluster region",
			objects: []runtime.Object{
				machineOwner("fr-par-2"),
				clusterOwner(),
				scalewayClusterOwner(true),
			},
			machine: func(m *infrav1.ScalewayMachine) {
				m.OwnerReferences = []metav1.OwnerReference{machineOwnerRef}
			},
		},
		{
			name: "private network disabled and machine outside the cluster region",
			objects: []runtime.Object{
				machineOwner("nl-ams-2"),
				clusterOwner(),
				scalewayClusterOwner(false),
			},
			machine: func(m *infrav1.ScalewayMachine) {
				m.OwnerReferences = []metav1.OwnerReference{machineOwnerRef}
			},
		},
		{
			name: "no owner machine",
			objects: []runtime.Object{
				clusterOwner(),
				scalewayClusterOwner(true),
			},
		},
		{
			name: "machine without cluster label",
			objects: []runtime.Object{
				machineOwnerWithoutCluster("fr-par-2"),
				clusterOwner(),
				scalewayClusterOwner(true),
			},
			machine: func(m *infrav1.ScalewayMachine) {
				m.OwnerReferences = []metav1.OwnerReference{machineOwnerRef}
			},
		},
		{
			name: "ScalewayCluster not found",
			objects: []runtime.Object{
				machineOwner("nl-ams-2"),
				clusterOwner(),
			},
			machine: func(m *infrav1.ScalewayMachine) {
				m.OwnerReferences = []metav1.OwnerReference{machineOwnerRef}
			},
		},
		{
			name: "empty failure domain defaults to the cluster region",
			objects: []runtime.Object{
				machineOwner(""),
				clusterOwner(),
				scalewayClusterOwner(true),
			},
			machine: func(m *infrav1.ScalewayMachine) {
				m.OwnerReferences = []metav1.OwnerReference{machineOwnerRef}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)

			scalewayMachine := &infrav1.ScalewayMachine{
				ObjectMeta: metav1.ObjectMeta{
					Namespace: "default",
					Name:      "machine",
				},
			}
			if tt.machine != nil {
				tt.machine(scalewayMachine)
			}

			v := &ScalewayMachineValidator{
				Client: fake.NewClientBuilder().
					WithScheme(s).
					WithRuntimeObjects(tt.objects...).
					Build(),
			}

			_, err := v.ValidateCreate(context.Background(), scalewayMachine)
			if tt.wantErr {
				g.Expect(err).To(HaveOccurred())
				g.Expect(err.Error()).To(ContainSubstring("outside region fr-par"))
				return
			}

			g.Expect(err).ToNot(HaveOccurred())
		})
	}
}

// machineOwner returns a CAPI Machine owning a ScalewayMachine, in the given
// zone and cluster.
func machineOwner(zone string) *clusterv1.Machine {
	m := machineOwnerWithoutCluster(zone)
	m.Labels[clusterv1.ClusterNameLabel] = "cluster"

	return m
}

func machineOwnerWithoutCluster(zone string) *clusterv1.Machine {
	return &clusterv1.Machine{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "default",
			Name:      "machine",
			Labels:    map[string]string{},
		},
		Spec: clusterv1.MachineSpec{
			FailureDomain: zone,
		},
	}
}

// clusterOwner returns a CAPI Cluster referencing the ScalewayCluster.
func clusterOwner() *clusterv1.Cluster {
	return &clusterv1.Cluster{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "default",
			Name:      "cluster",
		},
		Spec: clusterv1.ClusterSpec{
			InfrastructureRef: clusterv1.ContractVersionedObjectReference{
				Kind:     "ScalewayCluster",
				Name:     "cluster",
				APIGroup: infrav1.GroupVersion.Group,
			},
		},
	}
}

// scalewayClusterOwner returns a ScalewayCluster in fr-par, with the Private
// Network enabled or not.
func scalewayClusterOwner(pnEnabled bool) *infrav1.ScalewayCluster {
	return &infrav1.ScalewayCluster{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: "default",
			Name:      "cluster",
		},
		Spec: infrav1.ScalewayClusterSpec{
			Region: "fr-par",
			Network: infrav1.ScalewayClusterNetwork{
				PrivateNetwork: infrav1.PrivateNetworkSpec{
					Enabled: &pnEnabled,
				},
			},
		},
	}
}
