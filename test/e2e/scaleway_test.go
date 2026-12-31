//go:build e2e

package e2e

import (
	"fmt"
	"os"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/scaleway/scaleway-sdk-go/scw"
)

var _ = Describe("Workload cluster creation", func() {
	Context("Running the CAPSClusterDeploymentSpec with the default flavor", func() {
		BeforeEach(func() { requireEnv(instanceImageVariables...) })

		CAPSClusterDeploymentSpec(func() CAPSClusterDeploymentSpecInput {
			return CAPSClusterDeploymentSpecInput{
				E2EConfig:                e2eConfig,
				ClusterctlConfigPath:     clusterctlConfigPath,
				BootstrapClusterProxy:    bootstrapClusterProxy,
				ArtifactFolder:           artifactFolder,
				SkipCleanup:              skipCleanup,
				ControlPlaneMachineCount: 3,
				WorkerMachineCount:       2,
				Flavor:                   "",
			}
		})
	})

	Context("Running the CAPSClusterDeploymentSpec with the private-network flavor", func() {
		BeforeEach(func() { requireEnv(instanceImageVariables...) })

		CAPSClusterDeploymentSpec(func() CAPSClusterDeploymentSpecInput {
			return CAPSClusterDeploymentSpecInput{
				E2EConfig:                e2eConfig,
				ClusterctlConfigPath:     clusterctlConfigPath,
				BootstrapClusterProxy:    bootstrapClusterProxy,
				ArtifactFolder:           artifactFolder,
				SkipCleanup:              skipCleanup,
				ControlPlaneMachineCount: 3,
				WorkerMachineCount:       2,
				Flavor:                   "private-network",
			}
		})
	})

	Context("Running the CAPSClusterDeploymentSpec with the private-network flavor and no public IPs", func() {
		BeforeEach(func() { requireEnv(instanceImageVariables...) })

		CAPSClusterDeploymentSpec(func() CAPSClusterDeploymentSpecInput {
			return CAPSClusterDeploymentSpecInput{
				E2EConfig:                e2eConfig,
				ClusterctlConfigPath:     clusterctlConfigPath,
				BootstrapClusterProxy:    bootstrapClusterProxy,
				ArtifactFolder:           artifactFolder,
				SkipCleanup:              skipCleanup,
				ControlPlaneMachineCount: 3,
				WorkerMachineCount:       2,
				Flavor:                   "private-network",
				ClusterctlVariables: map[string]string{
					"CONTROL_PLANE_MACHINE_IPV4": "false",
					"WORKER_MACHINE_IPV4":        "false",
					"PUBLIC_GATEWAYS":            "[{}]",
				},
			}
		})
	})

	Context("Running the CAPSClusterDeploymentSpec with front api custom port", func() {
		BeforeEach(func() { requireEnv(instanceImageVariables...) })

		CAPSClusterDeploymentSpec(func() CAPSClusterDeploymentSpecInput {
			return CAPSClusterDeploymentSpecInput{
				E2EConfig:                e2eConfig,
				ClusterctlConfigPath:     clusterctlConfigPath,
				BootstrapClusterProxy:    bootstrapClusterProxy,
				ArtifactFolder:           artifactFolder,
				SkipCleanup:              skipCleanup,
				ControlPlaneMachineCount: 3,
				WorkerMachineCount:       2,
				Flavor:                   "",
				ClusterctlVariables: map[string]string{
					"API_SERVER_PORT": "443",
				},
			}
		})
	})

	// Elastic Metal servers are billed and slow to deliver: these specs only
	// run when ELASTIC_METAL_ZONE and ELASTIC_METAL_SSH_KEY_ID are set. Run
	// them alone with E2E_LABEL_FILTER=elastic-metal.
	Context("Elastic Metal", Label("elastic-metal"), func() {
		BeforeEach(skipWithoutElasticMetal)

		// Elastic Metal control plane and workers, all attached to the
		// Private Network of the cluster.
		Context("Running the CAPSClusterDeploymentSpec with the elastic-metal-private-network flavor", func() {
			BeforeEach(skipUnlessElasticMetalInClusterRegion)

			CAPSClusterDeploymentSpec(func() CAPSClusterDeploymentSpecInput {
				return elasticMetalSpecInput("elastic-metal-private-network", true)
			})
		})

		// Instance control plane, Elastic Metal workers, all attached to the
		// Private Network of the cluster: the control plane is reached by
		// the Elastic Metal workers over the Private Network.
		Context("Running the CAPSClusterDeploymentSpec with the instance-em-private-network flavor", func() {
			BeforeEach(func() {
				skipUnlessElasticMetalInClusterRegion()
				requireEnv(hybridImageVariables...)
			})

			CAPSClusterDeploymentSpec(func() CAPSClusterDeploymentSpecInput {
				return hybridSpecInput("instance-em-private-network", true)
			})
		})

		// Instance control plane, Elastic Metal workers, without Private
		// Network: the nodes communicate over their public IPs.
		Context("Running the CAPSClusterDeploymentSpec with the instance-em flavor", func() {
			BeforeEach(func() { requireEnv(hybridImageVariables...) })

			CAPSClusterDeploymentSpec(func() CAPSClusterDeploymentSpecInput {
				return hybridSpecInput("instance-em", false)
			})
		})
	})
})

var (
	// instanceImageVariables are the image variables of the Instance flavors.
	instanceImageVariables = []string{"CONTROL_PLANE_MACHINE_IMAGE", "WORKER_MACHINE_IMAGE"}

	// hybridImageVariables are the image variables of the flavors with an
	// Instance control plane and Elastic Metal workers: the Elastic Metal
	// workers are installed from the OS catalog.
	hybridImageVariables = []string{"CONTROL_PLANE_MACHINE_IMAGE"}
)

// requireEnv fails the spec when one of the given environment variables is not set,
// for variables only some flavors need (e.g. Instance images).
func requireEnv(names ...string) {
	var missing []string

	for _, name := range names {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}

	Expect(missing).To(BeEmpty(), "Please set the missing variables using environment variables: %v", missing)
}

// skipUnlessElasticMetalInClusterRegion skips the Elastic Metal specs with a Private Network
// when ELASTIC_METAL_ZONE is not in SCW_REGION, as a Private Network spans a single region.
func skipUnlessElasticMetalInClusterRegion() {
	zone, err := scw.ParseZone(os.Getenv("ELASTIC_METAL_ZONE"))
	Expect(err).NotTo(HaveOccurred(), "ELASTIC_METAL_ZONE must be a valid zone")

	region, err := zone.Region()
	Expect(err).NotTo(HaveOccurred())

	if scwRegion := os.Getenv("SCW_REGION"); string(region) != scwRegion {
		Skip(fmt.Sprintf("ELASTIC_METAL_ZONE %s is not in SCW_REGION %s, skipping the Elastic Metal flavors with a Private Network", zone, scwRegion))
	}
}

// skipWithoutElasticMetal skips the Elastic Metal specs when their environment
// variables are not set.
func skipWithoutElasticMetal() {
	for _, v := range []string{"ELASTIC_METAL_ZONE", "ELASTIC_METAL_SSH_KEY_ID"} {
		if os.Getenv(v) == "" {
			Skip(fmt.Sprintf("%s is not set, skipping the Elastic Metal flavors", v))
		}
	}
}

// elasticMetalSpecInput returns the CAPSClusterDeploymentSpec input of the given Elastic Metal
// flavor from the ELASTIC_METAL_* variables; privateNetwork tells if it uses a Private Network.
func elasticMetalSpecInput(flavor string, privateNetwork bool) CAPSClusterDeploymentSpecInput {
	zone := os.Getenv("ELASTIC_METAL_ZONE")
	sshKeyID := os.Getenv("ELASTIC_METAL_SSH_KEY_ID")

	variables := map[string]string{
		"CONTROL_PLANE_FAILURE_DOMAINS":    fmt.Sprintf("[%q]", zone),
		"WORKER_FAILURE_DOMAIN":            zone,
		"CONTROL_PLANE_MACHINE_SSH_KEY_ID": sshKeyID,
		"WORKER_MACHINE_SSH_KEY_ID":        sshKeyID,
	}
	// kustomize (make generate-e2e) drops the quotes around the OS version
	// variable of the template: the value is quoted here so that it stays a
	// string (24.04 would be parsed as a number).
	osVersion := os.Getenv("ELASTIC_METAL_OS_VERSION")
	if osVersion == "" {
		osVersion = "26.04"
	}
	variables["CONTROL_PLANE_MACHINE_OS_VERSION"] = fmt.Sprintf("%q", osVersion)
	variables["WORKER_MACHINE_OS_VERSION"] = fmt.Sprintf("%q", osVersion)
	// The offer defaults to the one of the template, which is not available
	// in all zones.
	if offer := os.Getenv("ELASTIC_METAL_OFFER"); offer != "" {
		variables["CONTROL_PLANE_MACHINE_OFFER"] = offer
		variables["WORKER_MACHINE_OFFER"] = offer
	}

	return CAPSClusterDeploymentSpecInput{
		E2EConfig:                e2eConfig,
		ClusterctlConfigPath:     clusterctlConfigPath,
		BootstrapClusterProxy:    bootstrapClusterProxy,
		ArtifactFolder:           artifactFolder,
		SkipCleanup:              skipCleanup,
		ControlPlaneMachineCount: 1,
		WorkerMachineCount:       1,
		Flavor:                   flavor,
		IntervalsName:            "elastic-metal",
		ClusterctlVariables:      variables,
		NodeChecks:               &nodeChecks{PrivateNetwork: privateNetwork},
	}
}

// hybridSpecInput returns the CAPSClusterDeploymentSpec input of a flavor with an Instance control
// plane (from the e2e environment, in INSTANCE_ZONE or the first zone of SCW_REGION) and EM workers.
func hybridSpecInput(flavor string, privateNetwork bool) CAPSClusterDeploymentSpecInput {
	input := elasticMetalSpecInput(flavor, privateNetwork)

	for _, v := range []string{
		"CONTROL_PLANE_FAILURE_DOMAINS",
		"CONTROL_PLANE_MACHINE_SSH_KEY_ID",
		"CONTROL_PLANE_MACHINE_OS_VERSION",
		"CONTROL_PLANE_MACHINE_OFFER",
	} {
		delete(input.ClusterctlVariables, v)
	}

	if instanceZone := os.Getenv("INSTANCE_ZONE"); instanceZone != "" {
		zone, err := scw.ParseZone(instanceZone)
		Expect(err).NotTo(HaveOccurred(), "INSTANCE_ZONE must be a valid zone")

		region, err := zone.Region()
		Expect(err).NotTo(HaveOccurred())
		Expect(string(region)).To(Equal(os.Getenv("SCW_REGION")),
			"INSTANCE_ZONE %s must be in SCW_REGION: the control plane Instances are created in the region of the cluster", zone)

		input.ClusterctlVariables["CONTROL_PLANE_FAILURE_DOMAINS"] = fmt.Sprintf("[%q]", zone)
	}

	return input
}
