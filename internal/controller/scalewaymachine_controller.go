package controller

import (
	"context"
	"errors"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/annotations"
	"sigs.k8s.io/cluster-api/util/predicates"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	infrav1alpha1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha1" //nolint:staticcheck
	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/scope"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/service/scaleway"
)

// ScalewayMachineReconciler reconciles a ScalewayMachine object
type ScalewayMachineReconciler struct {
	client.Client

	createScalewayMachineService scalewayMachineServiceCreator
}

// scalewayMachineServiceCreator is a function that creates a new scalewayMachineService reconciler.
type scalewayMachineServiceCreator func(machineScope *scope.Machine) *scalewayMachineService

// NewScalewayMachineReconciler returns a new ScalewayMachineReconciler.
func NewScalewayMachineReconciler(c client.Client) *ScalewayMachineReconciler {
	return &ScalewayMachineReconciler{
		Client:                       c,
		createScalewayMachineService: newScalewayMachineService,
	}
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=scalewaymachines,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=scalewaymachines/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=scalewaymachines/finalizers,verbs=update
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=machines;machines/status,verbs=get;list;watch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
func (r *ScalewayMachineReconciler) Reconcile(ctx context.Context, req ctrl.Request) (_ ctrl.Result, retErr error) {
	log := logf.FromContext(ctx)

	scalewayMachine := &infrav1.ScalewayMachine{}
	err := r.Get(ctx, req.NamespacedName, scalewayMachine)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// Fetch the Machine.
	machine, err := util.GetOwnerMachine(ctx, r.Client, scalewayMachine.ObjectMeta)
	if err != nil {
		return ctrl.Result{}, err
	}

	if machine == nil {
		log.Info("Machine Controller has not yet set OwnerRef")
		return ctrl.Result{}, nil
	}

	log = log.WithValues("machine", machine.Name)

	// Fetch the Cluster.
	cluster, err := util.GetClusterFromMetadata(ctx, r.Client, machine.ObjectMeta)
	if err != nil {
		log.Info("Machine is missing cluster label or cluster does not exist")
		return ctrl.Result{}, nil
	}

	log = log.WithValues("cluster", cluster.Name)

	log = log.WithValues("ScalewayCluster", cluster.Spec.InfrastructureRef.Name)
	scalewayCluster := &infrav1.ScalewayCluster{}
	if err := r.Client.Get(ctx, client.ObjectKey{
		Namespace: scalewayMachine.Namespace,
		Name:      cluster.Spec.InfrastructureRef.Name,
	}, scalewayCluster); err != nil {
		log.Info("ScalewayCluster is not available yet")
		return ctrl.Result{}, nil
	}

	// Create the cluster scope
	clusterScope, err := scope.NewCluster(ctx, &scope.ClusterParams{
		Client:          r.Client,
		Cluster:         cluster,
		ScalewayCluster: scalewayCluster,
	})
	if err != nil {
		return ctrl.Result{}, err
	}

	// Create the machine scope
	machineScope, err := scope.NewMachine(&scope.MachineParams{
		Client:          r.Client,
		ClusterScope:    clusterScope,
		Machine:         machine,
		ScalewayMachine: scalewayMachine,
	})
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to create scope: %w", err)
	}

	// Always close the scope when exiting this function so we can persist any ScalewayMachine changes.
	defer func() {
		if err := machineScope.Close(ctx); err != nil && retErr == nil {
			retErr = err
		}
	}()

	if annotations.IsPaused(cluster, scalewayMachine) {
		log.Info("ScalewayMachine or linked Cluster is marked as paused. Won't reconcile normally")
		return ctrl.Result{}, nil
	}

	// Replace legacy finalizer with the up-to-date one.
	if migrateFinalizer(scalewayMachine, infrav1alpha1.MachineFinalizer, infrav1.ScalewayMachineFinalizer) {
		if err := machineScope.PatchObject(ctx); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Handle deleted machines
	if !scalewayMachine.ObjectMeta.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, machineScope)
	}

	// Handle non-deleted machines
	return r.reconcileNormal(ctx, machineScope, clusterScope)
}

func (r *ScalewayMachineReconciler) reconcileNormal(ctx context.Context, machineScope *scope.Machine, clusterScope *scope.Cluster) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	log.Info("Reconciling ScalewayMachine")

	scalewayMachine := machineScope.ScalewayMachine

	// Register our finalizer immediately to avoid orphaning Scaleway resources on delete
	if controllerutil.AddFinalizer(scalewayMachine, infrav1.ScalewayMachineFinalizer) {
		if err := machineScope.PatchObject(ctx); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Make sure the Cluster Infrastructure is ready.
	// The Cluster watch will trigger a new reconciliation once it is.
	if !ptr.Deref(clusterScope.Cluster.Status.Initialization.InfrastructureProvisioned, false) {
		log.Info("Cluster infrastructure is not ready yet")
		return ctrl.Result{}, nil
	}

	// Make sure bootstrap data is available and populated.
	// The Machine watch will trigger a new reconciliation once it is.
	if machineScope.Machine.Spec.Bootstrap.DataSecretName == nil {
		log.Info("Bootstrap data secret reference is not yet available")
		return ctrl.Result{}, nil
	}

	if err := r.createScalewayMachineService(machineScope).Reconcile(ctx); err != nil {
		// Handle terminal & transient errors
		var reconcileError *scaleway.ReconcileError
		if errors.As(err, &reconcileError) && reconcileError.RequeueAfter() != 0 {
			log.Info(fmt.Sprintf("Transient failure to reconcile ScalewayMachine, retrying: %s", reconcileError.Error()))
			return ctrl.Result{RequeueAfter: reconcileError.RequeueAfter()}, nil
		}

		return ctrl.Result{}, fmt.Errorf("failed to reconcile machine services: %w", err)
	}

	scalewayMachine.Status.Initialization.Provisioned = new(true)

	return ctrl.Result{}, nil
}

func (r *ScalewayMachineReconciler) reconcileDelete(ctx context.Context, machineScope *scope.Machine) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	log.Info("Reconciling ScalewayMachine delete")

	if err := r.createScalewayMachineService(machineScope).Delete(ctx); err != nil {
		// Handle transient errors
		var reconcileError *scaleway.ReconcileError
		if errors.As(err, &reconcileError) && reconcileError.RequeueAfter() != 0 {
			log.Info(fmt.Sprintf("Transient failure to reconcile ScalewayMachine, retrying: %s", reconcileError.Error()))
			return ctrl.Result{RequeueAfter: reconcileError.RequeueAfter()}, nil
		}

		return ctrl.Result{}, fmt.Errorf("failed to delete machine services: %w", err)
	}

	// Machine is deleted so remove the finalizer.
	controllerutil.RemoveFinalizer(machineScope.ScalewayMachine, infrav1.ScalewayMachineFinalizer)

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *ScalewayMachineReconciler) SetupWithManager(mgr ctrl.Manager, options controller.Options) error {
	scalewayMachineMapper, err := util.ClusterToTypedObjectsMapper(r.Client, &infrav1.ScalewayMachineList{}, mgr.GetScheme())
	if err != nil {
		return fmt.Errorf("failed to create mapper for Cluster to ScalewayMachines: %w", err)
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&infrav1.ScalewayMachine{}).
		// Watch for changes to Machine and enqueue requests for ScalewayMachine
		// when the bootstrap data secret becomes available in order to create the server,
		// and when the NodeRef becomes available in order to remove cloud-init user data.
		Watches(
			&clusterv1.Machine{},
			handler.EnqueueRequestsFromMapFunc(util.MachineToInfrastructureMapFunc(infrav1.GroupVersion.WithKind("ScalewayMachine"))),
			builder.WithPredicates(machineUpdateBootstrapDataOrNodeRefAvailable()),
		).
		// Add a watch on clusterv1.Cluster object for pause/unpause & ready notifications.
		Watches(
			&clusterv1.Cluster{},
			handler.EnqueueRequestsFromMapFunc(scalewayMachineMapper),
			builder.WithPredicates(predicates.ClusterPausedTransitionsOrInfrastructureProvisioned(mgr.GetScheme(), mgr.GetLogger())),
		).
		WithOptions(options).
		Named("scalewaymachine").
		Complete(r)
}

// machineUpdateBootstrapDataOrNodeRefAvailable is a predicate that checks if the
// Machine's bootstrap data secret name or NodeRef has become available.
func machineUpdateBootstrapDataOrNodeRefAvailable() predicate.Funcs {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldMachine, ok := e.ObjectOld.(*clusterv1.Machine)
			if !ok {
				return false
			}

			newMachine, ok := e.ObjectNew.(*clusterv1.Machine)
			if !ok {
				return false
			}

			bootstrapDataAvailable := oldMachine.Spec.Bootstrap.DataSecretName == nil &&
				newMachine.Spec.Bootstrap.DataSecretName != nil
			nodeRefAvailable := !oldMachine.Status.NodeRef.IsDefined() && newMachine.Status.NodeRef.IsDefined()

			return bootstrapDataAvailable || nodeRefAvailable
		},
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	}
}
