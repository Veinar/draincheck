package inventory

import (
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestCronJobOf(t *testing.T) {
	job := func(namespace, name string, refs []metav1.OwnerReference) batchv1.Job {
		return batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, OwnerReferences: refs}}
	}
	jobs := []batchv1.Job{
		job("shop", "report-1", controlledByAPI("batch/v1", "CronJob", "report")),
		job("other", "report-1", controlledByAPI("batch/v1", "CronJob", "elsewhere")),
		job("shop", "migrate", nil),
		job("shop", "operated", controlledByAPI("example.io/v1", "CronJob", "custom")),
		job("shop", "workflow", controlledByAPI("batch/v1", "Workflow", "flow")),
		job("shop", "loose", []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "CronJob", Name: "report"}}),
	}
	r := NewOwnerResolver(NewSnapshot(nil, nil, nil, nil, time.Time{}, WithWorkloads(Workloads{Jobs: jobs})))
	jobOwner := func(group, name string) Owner {
		return Owner{APIGroup: group, Kind: "Job", Namespace: "shop", Name: name}
	}
	report := Owner{APIGroup: "batch", Kind: "CronJob", Namespace: "shop", Name: "report"}

	tests := []struct {
		name  string
		owner Owner
		want  Owner
		ok    bool
	}{
		{"a Job of a CronJob", jobOwner("batch", "report-1"), report, true},
		{"a Job without a controller", jobOwner("batch", "migrate"), Owner{}, false},
		{"a Job that is not in the snapshot", jobOwner("batch", "gone"), Owner{}, false},
		{"a CronJob kind of another API group", jobOwner("batch", "operated"), Owner{}, false},
		{"a Job controlled by another kind", jobOwner("batch", "workflow"), Owner{}, false},
		{"a reference that is not the controller", jobOwner("batch", "loose"), Owner{}, false},
		{"a Job kind of another API group", jobOwner("example.io", "report-1"), Owner{}, false},
		{"an owner that is not a Job", Owner{APIGroup: "apps", Kind: "StatefulSet", Namespace: "shop", Name: "report-1"}, Owner{}, false},
		{"no owner", Owner{}, Owner{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := r.CronJobOf(tt.owner)
			if got != tt.want || ok != tt.ok {
				t.Errorf("CronJobOf(%+v) = %+v, %v; want %+v, %v", tt.owner, got, ok, tt.want, tt.ok)
			}
		})
	}
}
