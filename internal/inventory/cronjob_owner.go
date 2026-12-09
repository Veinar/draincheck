package inventory

// CronJobOf returns the CronJob that controls the Job o names. ok is false when
// o is not a batch Job, the Job is not in the snapshot, or no batch CronJob
// controls it. Resolve does not take this step: only a caller that wants every
// run of a CronJob as one workload asks for it.
func (r *OwnerResolver) CronJobOf(o Owner) (cronJob Owner, ok bool) {
	if o.APIGroup != "batch" || o.Kind != "Job" {
		return Owner{}, false
	}
	ref, found := r.jobs[replicaSetKey{o.Namespace, o.Name}]
	if !found || ref.Kind != "CronJob" || apiGroupOf(ref.APIVersion) != "batch" {
		return Owner{}, false
	}
	return Owner{APIGroup: "batch", Kind: ref.Kind, Namespace: o.Namespace, Name: ref.Name}, true
}
