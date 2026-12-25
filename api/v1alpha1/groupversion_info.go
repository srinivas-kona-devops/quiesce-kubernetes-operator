// Package v1alpha1 contains the Quiesce API schema definitions.
//
// +kubebuilder:object:generate=true
// +groupName=quiesce.dev
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	// GroupVersion is the group and version used to register these objects.
	GroupVersion = schema.GroupVersion{Group: "quiesce.dev", Version: "v1alpha1"}

	// SchemeBuilder collects functions that add types to a scheme.
	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)

	// AddToScheme adds the types in this group-version to the given scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(GroupVersion,
		&MaintenanceWindow{},
		&MaintenanceWindowList{},
		&MaintenanceRun{},
		&MaintenanceRunList{},
	)
	metav1.AddToGroupVersion(scheme, GroupVersion)
	return nil
}
