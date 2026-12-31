//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"strings"

	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/test/framework"
	"sigs.k8s.io/controller-runtime/pkg/client"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
)

const (
	// providedNodeIPAnnotation is set by kubelet from --node-ip with --cloud-provider=external:
	// with no cloud controller manager in the e2e, it is where the node IP is read from.
	providedNodeIPAnnotation = "alpha.kubernetes.io/provided-node-ip"

	elasticMetalProviderIDPrefix = "scaleway://baremetal/"
	instanceProviderIDPrefix     = "scaleway://instance/"
)

// nodeChecks are the checks run on the Nodes of the workload cluster once it
// is ready.
type nodeChecks struct {
	// PrivateNetwork is true when the machines of the cluster are attached to
	// a Private Network: the Nodes must use their private IP as node IP.
	PrivateNetwork bool
}

// verifyNodesInput is the input of verifyNodes.
type verifyNodesInput struct {
	BootstrapClusterProxy framework.ClusterProxy
	Namespace             string
	ClusterName           string
	Checks                nodeChecks
}

// verifyNodes checks that each Node has the provider ID prefix of its machine type and, with a
// Private Network, the private IP of its machine as node IP (no node IP otherwise).
func verifyNodes(ctx context.Context, input verifyNodesInput) {
	machines := &infrav1.ScalewayMachineList{}
	Expect(input.BootstrapClusterProxy.GetClient().List(ctx, machines, client.InNamespace(input.Namespace))).
		To(Succeed(), "Failed to list the ScalewayMachines of namespace %s", input.Namespace)

	machinesByProviderID := make(map[string]*infrav1.ScalewayMachine, len(machines.Items))
	for i := range machines.Items {
		machinesByProviderID[machines.Items[i].Spec.ProviderID] = &machines.Items[i]
	}

	workloadClient := input.BootstrapClusterProxy.GetWorkloadCluster(ctx, input.Namespace, input.ClusterName).GetClient()

	nodes := &corev1.NodeList{}
	Expect(workloadClient.List(ctx, nodes)).To(Succeed(), "Failed to list the Nodes of cluster %s", input.ClusterName)
	Expect(nodes.Items).To(HaveLen(len(machines.Items)), "Every ScalewayMachine of cluster %s must have a Node", input.ClusterName)

	for i := range nodes.Items {
		node := &nodes.Items[i]

		machine, ok := machinesByProviderID[node.Spec.ProviderID]
		Expect(ok).To(BeTrue(), "Node %s has no ScalewayMachine with provider ID %q", node.Name, node.Spec.ProviderID)

		Expect(node.Spec.ProviderID).To(HavePrefix(expectedProviderIDPrefix(machine)),
			"Node %s has the provider ID of another machine type than its ScalewayMachine %s (%s)", node.Name, machine.Name, machine.Spec.Type)

		nodeIP, hasNodeIP := node.Annotations[providedNodeIPAnnotation]

		if !input.Checks.PrivateNetwork {
			Expect(hasNodeIP).To(BeFalse(), "Node %s sets node IP %s while the cluster has no Private Network", node.Name, nodeIP)

			continue
		}

		privateIPs := machineAddresses(machine, clusterv1.MachineInternalIP)
		Expect(privateIPs).ToNot(BeEmpty(), "ScalewayMachine %s has no private IP while the cluster has a Private Network", machine.Name)
		Expect(nodeIP).To(BeElementOf(privateIPs),
			"Node %s must use the private IP of ScalewayMachine %s (%s) as node IP, got %q", node.Name, machine.Name, strings.Join(privateIPs, ", "), nodeIP)
	}
}

// expectedProviderIDPrefix returns the provider ID prefix of the Node of the
// given ScalewayMachine.
func expectedProviderIDPrefix(machine *infrav1.ScalewayMachine) string {
	if machine.Spec.Type == infrav1.MachineTypeElasticMetal {
		return elasticMetalProviderIDPrefix
	}

	return instanceProviderIDPrefix
}

// machineAddresses returns the addresses of the given type of the
// ScalewayMachine.
func machineAddresses(machine *infrav1.ScalewayMachine, addressType clusterv1.MachineAddressType) []string {
	var addresses []string

	for _, address := range machine.Status.Addresses {
		if address.Type == addressType {
			addresses = append(addresses, address.Address)
		}
	}

	return addresses
}

func (c nodeChecks) String() string {
	return fmt.Sprintf("privateNetwork=%t", c.PrivateNetwork)
}
