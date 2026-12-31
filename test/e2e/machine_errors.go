//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/cluster-api/test/framework"
	"sigs.k8s.io/controller-runtime/pkg/client"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
)

const (
	// machineErrorTimeoutEnv is the environment variable overriding how long a
	// ScalewayMachine may report the same non-transient error before the spec
	// fails, e.g. "0" to fail as soon as an error is reported.
	machineErrorTimeoutEnv = "E2E_MACHINE_ERROR_TIMEOUT"

	// defaultMachineErrorTimeout tolerates short-lived errors of a normal provisioning (e.g. a locked
	// Load Balancer), while failing in minutes on persistent ones (e.g. an offer out of stock).
	defaultMachineErrorTimeout = 2 * time.Minute

	// transientErrorSuffix ends the condition messages of transient errors (see
	// scaleway.WithTransientError): they report a normal wait, not an error.
	transientErrorSuffix = "Object will be requeued after"
)

// machineErrorTimeout returns how long a ScalewayMachine may report the same
// non-transient error before the spec fails.
func machineErrorTimeout() time.Duration {
	v := os.Getenv(machineErrorTimeoutEnv)
	if v == "" {
		return defaultMachineErrorTimeout
	}

	if v == "0" {
		return 0
	}

	d, err := time.ParseDuration(v)
	Expect(err).NotTo(HaveOccurred(), "%s must be a duration (e.g. 2m, or 0)", machineErrorTimeoutEnv)

	return d
}

// waitForScalewayMachinesProvisionedInput is the input of
// waitForScalewayMachinesProvisioned.
type waitForScalewayMachinesProvisionedInput struct {
	Lister    framework.Lister
	Namespace string
	// Expected is the number of ScalewayMachines of the cluster (control
	// plane and workers).
	Expected int64
	// ErrorTimeout is how long a ScalewayMachine may report the same
	// non-transient error before failing.
	ErrorTimeout time.Duration
}

// waitForScalewayMachinesProvisioned waits for the ScalewayMachines to have a provider ID, failing
// as soon as one reports the same non-transient error for input.ErrorTimeout.
func waitForScalewayMachinesProvisioned(ctx context.Context, input waitForScalewayMachinesProvisionedInput, intervals ...any) {
	type reportedError struct {
		message string
		since   time.Time
	}

	reported := map[string]reportedError{}

	Eventually(func() error {
		machines := &infrav1.ScalewayMachineList{}
		if err := input.Lister.List(ctx, machines, client.InNamespace(input.Namespace)); err != nil {
			return fmt.Errorf("failed to list ScalewayMachines: %w", err)
		}

		var provisioned int64

		for i := range machines.Items {
			machine := &machines.Items[i]

			if machine.Spec.ProviderID != "" {
				provisioned++
				delete(reported, machine.Name)

				continue
			}

			message := nonTransientError(machine)
			if message == "" {
				delete(reported, machine.Name)

				continue
			}

			// The error is timed from the first time this message is seen: a
			// new error message restarts the timer.
			r, ok := reported[machine.Name]
			if !ok || r.message != message {
				r = reportedError{message: message, since: time.Now()}
				reported[machine.Name] = r
			}

			if time.Since(r.since) >= input.ErrorTimeout {
				return StopTrying(fmt.Sprintf(
					"ScalewayMachine %s/%s reported a non-transient error for %s (override with %s): %s",
					input.Namespace, machine.Name, time.Since(r.since).Round(time.Second), machineErrorTimeoutEnv, message,
				))
			}
		}

		if provisioned < input.Expected {
			return fmt.Errorf("%d of %d ScalewayMachines are provisioned", provisioned, input.Expected)
		}

		return nil
	}, intervals...).Should(Succeed(), "ScalewayMachines of namespace %s were not provisioned", input.Namespace)
}

// nonTransientError returns the message of the first condition of the
// ScalewayMachine reporting a reconciliation failure (e.g. InstanceReady or
// ElasticMetalReady) that is not a transient error, or "" if there is none.
func nonTransientError(machine *infrav1.ScalewayMachine) string {
	for _, condition := range machine.Status.Conditions {
		if condition.Type == infrav1.ScalewayMachineReadyCondition ||
			condition.Status != metav1.ConditionFalse ||
			condition.Reason != infrav1.ReconciliationFailedReason ||
			strings.Contains(condition.Message, transientErrorSuffix) {
			continue
		}

		return fmt.Sprintf("%s: %s", condition.Type, condition.Message)
	}

	return ""
}
