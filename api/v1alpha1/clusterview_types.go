/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// ClusterViewSpec defines the desired state of ClusterView
type ClusterViewSpec struct {
	// INSERT ADDITIONAL SPEC FIELDS - desired state of cluster
	// Important: Run "make" to regenerate code after modifying this file
	// The following markers will use OpenAPI v3 schema to validate the value
	// More info: https://book.kubebuilder.io/reference/markers/crd-validation.html

	// Namespaces limits pod observation. Empty means all namespaces.
	// +optional
	Namespaces []string `json:"namespaces,omitempty"`

	// RefreshInterval recomputes status periodically even without watch events.
	// +optional
	// +kubebuilder:default="30s"
	RefreshInterval metav1.Duration `json:"refreshInterval,omitempty"`
}

type NodeSummary struct {
	Name              string            `json:"name"`
	Ready             bool              `json:"ready"`
	Unschedulable     bool              `json:"unschedulable"`
	PodCount          int32             `json:"podCount"`
	CPUCapacity       resource.Quantity `json:"cpuCapacity"`
	CPUAllocatable    resource.Quantity `json:"cpuAllocatable"`
	MemoryCapacity    resource.Quantity `json:"memoryCapacity"`
	MemoryAllocatable resource.Quantity `json:"memoryAllocatable"`
}

// ClusterViewStatus defines the observed state of ClusterView.
type ClusterViewStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file

	// For Kubernetes API conventions, see:
	// https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md#typical-status-properties

	// conditions represent the current state of the ClusterView resource.
	// Each condition has a unique type and reflects the status of a specific aspect of the resource.
	//
	// Standard condition types include:
	// - "Available": the resource is fully functional
	// - "Progressing": the resource is being created or updated
	// - "Degraded": the resource failed to reach or maintain its desired state
	//
	// The status of each condition is one of True, False, or Unknown.
	// +optional
	ObservedAt    metav1.Time `json:"observedAt,omitempty"`
	NodeCount     int32       `json:"nodeCount"`
	ReadyNodes    int32       `json:"readyNodes"`
	NotReadyNodes int32       `json:"notReadyNodes"`
	PodCount      int32       `json:"podCount"`
	// +optional
	PodPhaseCounts map[string]int32 `json:"podPhaseCounts,omitempty"`
	// +optional
	Nodes []NodeSummary `json:"nodes,omitempty"`
	// +optional
	// +listType=map
	// +listMapKey=type
	// +patchStrategy=merge
	// +patchMergeKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Nodes",type=integer,JSONPath=`.status.nodeCount`
// +kubebuilder:printcolumn:name="Ready",type=integer,JSONPath=`.status.readyNodes`
// +kubebuilder:printcolumn:name="Pods",type=integer,JSONPath=`.status.podCount`
// +kubebuilder:printcolumn:name="Observed",type=date,JSONPath=`.status.observedAt`

// ClusterView is the Schema for the clusterviews API
type ClusterView struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of ClusterView
	// +required
	Spec ClusterViewSpec `json:"spec"`

	// status defines the observed state of ClusterView
	// +optional
	Status ClusterViewStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ClusterViewList contains a list of ClusterView
type ClusterViewList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ClusterView `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &ClusterView{}, &ClusterViewList{})
		return nil
	})
}
