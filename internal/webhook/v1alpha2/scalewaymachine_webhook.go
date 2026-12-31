package v1alpha2

import (
	"context"
	"fmt"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/scaleway/scaleway-sdk-go/scw"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/cluster-api/util"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infrav1 "github.com/scaleway/cluster-api-provider-scaleway/api/v1alpha2"
	"github.com/scaleway/cluster-api-provider-scaleway/internal/util/compare"
)

// nolint:unused
// log is for logging in this package.
var scalewaymachinelog = logf.Log.WithName("scalewaymachine-resource")

// ScalewayMachineValidator struct is responsible for validating the ScalewayMachine resource
// when it is created, updated, or deleted.
//
// NOTE: The +kubebuilder:object:generate=false marker prevents controller-gen from generating DeepCopy methods,
// as this struct is used only for temporary operations and does not need to be deeply copied.
type ScalewayMachineValidator struct {
	Client client.Client
}

// SetupScalewayMachineWebhookWithManager registers the webhook for ScalewayMachine in the manager.
func SetupScalewayMachineWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr, &infrav1.ScalewayMachine{}).
		WithValidator(&ScalewayMachineValidator{Client: mgr.GetClient()}).
		Complete()
}

func ignoreProviderID(old infrav1.ScalewayMachineSpec) cmp.Option {
	if old.ProviderID == "" {
		return cmpopts.IgnoreFields(infrav1.ScalewayMachineSpec{}, "ProviderID")
	}
	return cmp.AllowUnexported()
}

// +kubebuilder:webhook:path=/validate-infrastructure-cluster-x-k8s-io-v1alpha2-scalewaymachine,mutating=false,failurePolicy=fail,sideEffects=None,groups=infrastructure.cluster.x-k8s.io,resources=scalewaymachines,verbs=create;update,versions=v1alpha2,name=vscalewaymachine-v1alpha2.kb.io,admissionReviewVersions=v1

// ValidateCreate implements admission.Validator so a webhook will be registered for the type ScalewayMachine.
func (v *ScalewayMachineValidator) ValidateCreate(ctx context.Context, obj *infrav1.ScalewayMachine) (admission.Warnings, error) {
	scalewaymachinelog.Info("Validation for ScalewayMachine upon creation", "name", obj.GetName())

	if err := v.validatePrivateNetworkRegion(ctx, obj); err != nil {
		return nil, err
	}

	return nil, nil
}

func (v *ScalewayMachineValidator) validatePrivateNetworkRegion(ctx context.Context, obj *infrav1.ScalewayMachine) error {
	machine, err := util.GetOwnerMachine(ctx, v.Client, obj.ObjectMeta)
	if err != nil || machine == nil {
		return nil
	}

	cluster, err := util.GetClusterFromMetadata(ctx, v.Client, machine.ObjectMeta)
	if err != nil || cluster == nil {
		return nil
	}

	if cluster.Spec.InfrastructureRef.Name == "" {
		return nil
	}

	scalewayCluster := &infrav1.ScalewayCluster{}
	if err := v.Client.Get(ctx, client.ObjectKey{
		Namespace: obj.Namespace,
		Name:      cluster.Spec.InfrastructureRef.Name,
	}, scalewayCluster); err != nil {
		return nil
	}

	if enabled := scalewayCluster.Spec.Network.PrivateNetwork.Enabled; enabled == nil || !*enabled {
		return nil
	}

	// An empty failure domain defaults to a zone of the cluster region: it
	// can never be out of region.
	if machine.Spec.FailureDomain == "" {
		return nil
	}

	zone, err := scw.ParseZone(machine.Spec.FailureDomain)
	if err != nil {
		return nil
	}

	zoneRegion, err := zone.Region()
	if err != nil {
		return nil
	}

	if zoneRegion == scw.Region(scalewayCluster.Spec.Region) {
		return nil
	}

	return apierrors.NewInvalid(infrav1.GroupVersion.WithKind("ScalewayMachine").GroupKind(), obj.Name, field.ErrorList{
		field.Forbidden(field.NewPath("spec"), fmt.Sprintf("machine zone %s is outside region %s of the cluster: machines of a cluster with a Private Network must be in the region of the cluster", zone, scalewayCluster.Spec.Region)),
	})
}

// ValidateUpdate implements admission.Validator so a webhook will be registered for the type ScalewayMachine.
func (v *ScalewayMachineValidator) ValidateUpdate(_ context.Context, oldObj *infrav1.ScalewayMachine, newObj *infrav1.ScalewayMachine) (admission.Warnings, error) {
	scalewaymachinelog.Info("Validation for ScalewayMachine upon update", "name", oldObj.GetName())

	var allErrs field.ErrorList

	opts := []cmp.Option{ignoreProviderID(oldObj.Spec)}

	equal, diff, err := compare.Diff(oldObj.Spec, newObj.Spec, opts...)
	if err != nil {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("failed to compare old and new ScalewayMachine: %v", err))
	}
	if !equal {
		allErrs = append(allErrs,
			field.Invalid(field.NewPath("spec"), newObj, fmt.Sprintf("ScalewayMachine spec. field is immutable. Please create a new resource instead. Diff: %s", diff)),
		)
	}

	if len(allErrs) == 0 {
		return nil, nil
	}

	return nil, apierrors.NewInvalid(infrav1.GroupVersion.WithKind("ScalewayMachine").GroupKind(), newObj.Name, allErrs)
}

// ValidateDelete implements admission.Validator so a webhook will be registered for the type ScalewayMachine.
func (v *ScalewayMachineValidator) ValidateDelete(_ context.Context, obj *infrav1.ScalewayMachine) (admission.Warnings, error) {
	scalewaymachinelog.Info("Validation for ScalewayMachine upon deletion", "name", obj.GetName())
	return nil, nil
}
