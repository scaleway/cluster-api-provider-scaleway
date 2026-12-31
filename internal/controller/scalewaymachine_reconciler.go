package controller

import (
	"context"
	"fmt"
	"slices"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/scope"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/instance"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway/metal"
)

type scalewayMachineService struct {
	scope *scope.Machine
	// services is the list of services that are reconciled by this controller.
	// The order of the services is important as it determines the order in which the services are reconciled.
	services  []scaleway.ServiceReconciler
	Reconcile func(context.Context) error
	Delete    func(context.Context) error
}

func newScalewayMachineService(s *scope.Machine) *scalewayMachineService {
	scs := &scalewayMachineService{
		scope: s,
		services: []scaleway.ServiceReconciler{
			machineServiceFor(s),
		},
	}

	scs.Reconcile = scs.reconcile
	scs.Delete = scs.delete

	return scs
}

// machineServiceFor returns the Scaleway service reconciler corresponding to
// the type of the machine: instance or elastic-metal.
func machineServiceFor(s *scope.Machine) scaleway.ServiceReconciler {
	if s.MachineType() == infrav1.MachineTypeElasticMetal {
		return metal.New(s)
	}

	return instance.New(s)
}

// Reconcile reconciles all the services in a predetermined order.
func (s *scalewayMachineService) reconcile(ctx context.Context) error {
	for _, service := range s.services {
		if err := service.Reconcile(ctx); err != nil {
			return fmt.Errorf("failed to reconcile ScalewayMachine service %s: %w", service.Name(), err)
		}
	}

	return nil
}

// Delete reconciles all the services in a predetermined order.
func (s *scalewayMachineService) delete(ctx context.Context) error {
	for _, service := range slices.Backward(s.services) {
		if err := service.Delete(ctx); err != nil {
			return fmt.Errorf("failed to delete ScalewayMachine service %s: %w", service.Name(), err)
		}
	}

	return nil
}
