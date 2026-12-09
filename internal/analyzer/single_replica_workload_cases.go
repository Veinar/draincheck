package analyzer

import "github.com/Veinar/draincheck/internal/findings"

// The cases of SingleReplicaWorkload. A finding names one; the text is below.
const (
	singleReplicaWorkloadSingleReplica = "single_replica"
	// No pod of the workload is Ready: it is down before the drain starts.
	singleReplicaWorkloadNotReady = "not_ready"
)

// singleReplicaWorkloadCases holds the text of each case, keyed as findings.CaseKey does.
var singleReplicaWorkloadCases = findings.Catalog{
	findings.CaseKey(SingleReplicaWorkloadID, singleReplicaWorkloadSingleReplica): {
		Why:         "The workload is unavailable from the eviction until the new pod is Ready, and kubectl drain does not warn about it.",
		Remediation: "Confirm with `kubectl get <kind> -n <namespace> <name> -o jsonpath='{.spec.replicas}'` (1) and `kubectl get pdb -n <namespace>`. Then, safest first: run at least 2 replicas and wait until they are Ready, with a PodDisruptionBudget so a later drain keeps one up; or accept the downtime for this one. Replicas can also be raised by an autoscaler, which draincheck does not read.",
	},
	findings.CaseKey(SingleReplicaWorkloadID, singleReplicaWorkloadNotReady): {
		Why:         "The workload is already unavailable before this drain. Evicting the pod does not repair it by itself, and the replacement may not become Ready either.",
		Remediation: "Confirm with `kubectl get pods -n <namespace> -o wide` and `kubectl describe pod -n <namespace> <pod>` for the pod named in the finding. Then, safest first: find out why the pod is not Ready and fix it before the drain; or drain knowing the workload may stay down afterwards. Do not count the drain as the cause of an outage that was there before it.",
	},
}
