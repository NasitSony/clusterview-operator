package aggregate

import (
	"cmp"
	"slices"

	corev1 "k8s.io/api/core/v1"

	viewv1alpha1 "github.com/NasitSony/clusterview-operator/api/v1alpha1"
)

// ClusterState computes the aggregated view of nodes and pods. The controller
// writes this into ClusterView status and the HTTP API serves the same
// function's output, so the two can never disagree.
func ClusterState(nodes *corev1.NodeList, pods *corev1.PodList) viewv1alpha1.ClusterViewStatus {
	podsPerNode := map[string]int32{}
	phases := map[string]int32{}
	for i := range pods.Items {
		p := &pods.Items[i]
		phases[string(p.Status.Phase)]++
		if p.Spec.NodeName != "" {
			podsPerNode[p.Spec.NodeName]++
		}
	}

	st := viewv1alpha1.ClusterViewStatus{
		NodeCount:      int32(len(nodes.Items)),
		PodCount:       int32(len(pods.Items)),
		PodPhaseCounts: phases,
	}

	for i := range nodes.Items {
		n := &nodes.Items[i]
		ready := false
		for _, c := range n.Status.Conditions {
			if c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue {
				ready = true
			}
		}
		if ready {
			st.ReadyNodes++
		} else {
			st.NotReadyNodes++
		}
		st.Nodes = append(st.Nodes, viewv1alpha1.NodeSummary{
			Name:              n.Name,
			Ready:             ready,
			Unschedulable:     n.Spec.Unschedulable,
			PodCount:          podsPerNode[n.Name],
			CPUCapacity:       n.Status.Capacity[corev1.ResourceCPU],
			CPUAllocatable:    n.Status.Allocatable[corev1.ResourceCPU],
			MemoryCapacity:    n.Status.Capacity[corev1.ResourceMemory],
			MemoryAllocatable: n.Status.Allocatable[corev1.ResourceMemory],
		})
	}

	// Deterministic order — map iteration is random in Go, and without this
	// the status churns on every reconcile and change detection never fires.
	//sort.Slice(st.Nodes, func(i, j int) bool { return st.Nodes[i].Name < st.Nodes[j].Name })
	slices.SortFunc(st.Nodes, func(a, b viewv1alpha1.NodeSummary) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return st
}
