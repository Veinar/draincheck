package analyzer

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/Veinar/draincheck/internal/findings"
	"github.com/Veinar/draincheck/internal/inventory"
)

// SingleReplicaWorkloadID is the rule ID reported by SingleReplicaWorkload.
const SingleReplicaWorkloadID = "SINGLE_REPLICA_WORKLOAD"

// SingleReplicaWorkload reports a Deployment or StatefulSet that desires one
// replica and has a pod on a target node. The pod is evicted before its
// replacement is Ready, so the workload is unavailable in between, whether or
// not a PodDisruptionBudget exists. kubectl drain does not warn about it. It is
// RISK: the drain completes. When no pod of the workload is Ready, on any node,
// it is down already; the finding stays and its case says so.
//
// The count is the desired one, spec.replicas (1 when unset), not the number of
// live pods, so a rollout that briefly runs two pods is still one finding. A
// workload with a HorizontalPodAutoscaler is not special-cased. A pod whose
// workload is not in the snapshot is skipped, since its replica count is
// unknown. Terminal pods, pods already terminating (the drain is not what
// removes them) and pods kubectl drain never evicts (DaemonSet, static) are
// skipped. One finding per workload, pointing at it.
type SingleReplicaWorkload struct{}

// ID implements Rule.
func (SingleReplicaWorkload) ID() string { return SingleReplicaWorkloadID }

// Evaluate implements Rule.
func (SingleReplicaWorkload) Evaluate(in Input) []findings.Finding {
	if in.Snapshot == nil {
		return nil
	}

	desired := desiredReplicas(in.Snapshot)
	owners := inventory.NewOwnerResolver(in.Snapshot)
	pods := make(map[workloadKey][]findings.SingleReplicaPod)
	serving := make(map[workloadKey]bool) // workloads with a Ready pod on any node
	for _, pod := range in.Snapshot.Pods() {
		owner := owners.Resolve(pod)
		key := workloadKey{owner.Kind, owner.Namespace, owner.Name}
		if owner.APIGroup == "apps" && podReady(pod) {
			serving[key] = true
		}
		if !slices.Contains(in.Targets, pod.Spec.NodeName) || classifyPod(pod, owners, in.Drain).fate() != fateEvictedRescheduled {
			continue
		}
		if owner.APIGroup != "apps" || desired[key] != 1 {
			continue
		}
		pods[key] = append(pods[key], findings.SingleReplicaPod{Namespace: pod.Namespace, Name: pod.Name, Node: pod.Spec.NodeName})
	}

	var out []findings.Finding
	for key, ps := range pods {
		slices.SortFunc(ps, func(a, b findings.SingleReplicaPod) int {
			return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Node, b.Node))
		})
		caseID := singleReplicaWorkloadSingleReplica
		description := fmt.Sprintf("%s %s/%s has 1 replica and it runs on node %s.",
			key.kind, key.namespace, key.name, ps[0].Node)
		if !serving[key] {
			caseID = singleReplicaWorkloadNotReady
			description = fmt.Sprintf("%s %s/%s has 1 replica and its pod on node %s is not Ready.",
				key.kind, key.namespace, key.name, ps[0].Node)
		}
		out = append(out, findings.Finding{
			RuleID:      SingleReplicaWorkloadID,
			Severity:    findings.Risk,
			Resource:    findings.ResourceRef{Kind: key.kind, Namespace: key.namespace, Name: key.name},
			Evidence:    findings.SingleReplicaEvidence{OwnerKind: key.kind, OwnerName: key.name, Replicas: 1, Pods: ps},
			Case:        caseID,
			Description: description,
		})
	}
	return out
}
