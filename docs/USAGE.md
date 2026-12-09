# draincheck usage

> **Status: 0.x.** The collector, rules and the text and JSON reports are wired to the CLI. The exit codes, flag names, severity names and the top-level JSON fields are meant to hold; rule IDs, `evidence` fields and wording can still change (see *Stability* in the latest release section of [CHANGELOG.md](CHANGELOG.md)). Sections marked *planned* describe intended behaviour.

## Synopsis

```sh
draincheck --nodes NODE[,NODE...] [--kubeconfig PATH] [--context NAME] [--output text|json] [--verbose] [--fail-on blocked|risk|any] [--ignore-daemonsets] [--delete-emptydir-data] [--force] [--pod-selector SELECTOR] [--disable-eviction] [--debug]
draincheck --version
```

## Flags

| Flag           | Default                | Description                                                  |
| -------------- | ---------------------- | ------------------------------------------------------------ |
| `--nodes`      | none (required)        | Nodes to drain, comma-separated. `'*'` selects every node.   |
| `--kubeconfig` | standard loading rules | Path to the kubeconfig file.                                 |
| `--context`    | current context        | Kubeconfig context to use.                                   |
| `--output`     | `text`                 | `text` (human-readable) or `json`. |
| `--verbose`    | off                    | Text output only: print every finding in full instead of the compact layout. JSON always carries every finding. |
| `--fail-on`    | `blocked`              | Lowest finding level that makes the run exit `1`: `blocked`, `risk` or `any`. |
| `--ignore-daemonsets` | off             | As in `kubectl drain`: DaemonSet-managed pods are ignored. See [Drain flags](#drain-flags). |
| `--delete-emptydir-data` | off          | As in `kubectl drain`: pods that use `emptyDir` may be deleted. See [Drain flags](#drain-flags). |
| `--force`      | off                    | As in `kubectl drain`: pods that declare no controller may be deleted. See [Drain flags](#drain-flags). |
| `--pod-selector` | none (every pod)     | As in `kubectl drain`: a label selector; the drain acts only on the pods that match. See [Drain flags](#drain-flags). |
| `--disable-eviction` | off              | As in `kubectl drain`: pods are deleted instead of evicted, so PodDisruptionBudgets are not consulted. See [Drain flags](#drain-flags). |
| `--debug`      | off                    | Write one line to stderr for each action draincheck takes. The report on stdout does not change. See [Debug output](#debug-output). |
| `--version`    |                        | Print the version and exit.                                  |

`'*'` cannot be combined with node names. Quote it so the shell does not expand it. Surrounding whitespace in names is trimmed; empty names are error.

### Drain flags

These flags tell draincheck what you will pass to `kubectl drain`, with the same names, defaults and meaning. Without a flag, draincheck assumes kubectl is run without it. They are not passed on to anything: draincheck never drains.

| Flag | What it does today |
| --- | --- |
| `--pod-selector` | In effect. A pod the selector does not match is not touched by the drain, so no rule reports it (kubectl lists only the matching pods; checked with kubectl v1.36.1). The selector is a Kubernetes label selector such as `app=web` or `tier in (front,back)`; a selector that does not parse ends the run with exit `2`. The pods it leaves out are not looked at by any rule, so a finding about a workload may describe only part of it. With `--debug`, the `pod selector` line says how many pods on the target nodes were selected and how many left out. |
| `--ignore-daemonsets` | In effect for `POD_OWNERSHIP`. Without it, a DaemonSet pod on a target node is `BLOCKED`, because kubectl refuses it. With it, kubectl skips the pod and `POD_OWNERSHIP` reports nothing for that DaemonSet. |
| `--force` | In effect for `POD_OWNERSHIP`. Without it, a pod with no controller is `BLOCKED`, because kubectl refuses it. With it, kubectl deletes the pod and nothing recreates it, so the finding is a `RISK`. `--force` does not cover DaemonSet pods, as in kubectl, except a pod whose DaemonSet no longer exists: kubectl refuses it without `--force` (`--ignore-daemonsets` does not help) and evicts it with the flag, so that finding is `BLOCKED` and then `RISK` too. |
| `--delete-emptydir-data` | In effect for `POD_LOCAL_STORAGE`. Without it, a pod with an `emptyDir` volume on a target node is `BLOCKED`, because kubectl refuses it. With it, kubectl deletes the pod and the data in the volume is lost, so the finding is a `RISK`. |
| `--disable-eviction` | In effect for the `PDB_*` rules. `kubectl drain` then deletes the pods instead of evicting them, so no PodDisruptionBudget is consulted and those rules report nothing, however the budgets stand. Rules that do not read budgets (`SINGLE_REPLICA_WORKLOAD`, `POD_OWNERSHIP`, `POD_LOCAL_STORAGE`, and the node and taint rules) are unchanged. A deleted pod is gone without the graceful, budget-checked handover an eviction gives, so the silence is not safety; the finding that remains is the one you should read. With `--debug`, the `eviction disabled` line says how many budgets were not consulted. |

One difference from kubectl is known: when a pod's DaemonSet no longer exists, kubectl refuses the pod (or deletes it with `--force`), and draincheck treats it as DaemonSet-managed, because it does not read DaemonSets. The garbage collector removes such pods within seconds (observed on kind), so this is rare and short-lived.

## Examples

```sh
draincheck --nodes worker-02,worker-04
draincheck --nodes '*' --context staging --output json
draincheck --nodes worker-02 --output json --fail-on risk   # also fail CI on RISK
draincheck --nodes worker-02 --output json
draincheck --nodes worker-02 --pod-selector 'app in (web,api)'   # only the pods the drain will touch
```

## Findings

Each finding has exactly one severity. There is no `SAFE`.

| Severity  | Meaning                                                              |
| --------- | -------------------------------------------------------------------- |
| `BLOCKED` | The drain will not complete from the observed state without outside action; waiting does not fix it. |
| `RISK`    | The drain proceeds, possibly in steps or after waiting, but something is lost, degraded or delayed. |
| `UNKNOWN` | The outcome cannot be established reliably.                          |

`kubectl drain` retries a refused eviction until its timeout, which is why the definitions rest on whether waiting can fix the problem. [SPEC.md](SPEC.md#31-what-blocked-and-risk-mean-for-a-drain-that-retries) has the reasoning and worked examples.

Findings are sorted by namespace, kind and name.

### Grouping

A finding covers one cause, not one pod. A cause that reaches many pods, such as ten replicas behind one PodDisruptionBudget or a DaemonSet that runs on every node, is one finding. The pods and nodes it covers are listed in its `evidence`, so the JSON report holds every one of them. The text report shows one line per finding.

| Rule | One finding per | `resource` points at |
| --- | --- | --- |
| `PDB_DISRUPTION_BLOCKED` (`BLOCKED`) | PodDisruptionBudget | the PodDisruptionBudget |
| `PDB_DISRUPTION_BLOCKED` (`UNKNOWN`) | operator and namespace | the namespace |
| `PDB_UNSATISFIABLE` | PodDisruptionBudget | the PodDisruptionBudget |
| `PDB_BATCH_EXCEEDS_BUDGET` | PodDisruptionBudget | the PodDisruptionBudget |
| `PDB_STALE_STATUS` | PodDisruptionBudget | the PodDisruptionBudget |
| `PDB_SYNC_FAILED` | PodDisruptionBudget | the PodDisruptionBudget |
| `PDB_OVERLAPPING_SELECTORS` | pod | the pod |
| `NODE_NOT_SCHEDULABLE` | run (all affected nodes together) | the affected node names, joined by commas |
| `NO_REMAINING_NODES` | run | the target node names, joined by commas |
| `TARGET_NODE_NOT_READY` | target node | the node |
| `WORKLOAD_UNTOLERATED_TAINTS` | owning workload | the workload |
| `WORKLOAD_UNMATCHED_NODE_LABELS` | owning workload | the workload |
| `WORKLOAD_PLACEMENT_COMBINED` | owning workload | the workload |
| `SINGLE_REPLICA_WORKLOAD` | Deployment or StatefulSet | the workload |
| `ALL_REPLICAS_ON_TARGETS` | Deployment or StatefulSet | the workload |
| `POD_OWNERSHIP` | DaemonSet, node (for its static pods) or pod without a controller | the DaemonSet, node or pod |
| `POD_LOCAL_STORAGE` | owning workload; a pod without a controller is its own | the workload or the pod |
| `MISSING_RESOURCE_REQUESTS` | owning workload | the workload; a pod without a controller is its own workload |
| `POD_STUCK_TERMINATING` | pod | the pod |

An operator that keeps a PodDisruptionBudget for every node is grouped by the operator and the namespace. The operator is the API group and kind of the custom resource that controls the pods. The budgets of one operator in one namespace are one finding, however many nodes they cover, and each budget stays visible in `evidence.pdbs` with its numbers, nodes and pods. The same operator in another namespace, or another operator in the same namespace, is a finding of its own.

## Text output

`--output text` (the default) writes a human-readable report to stdout. Findings are grouped by severity, `BLOCKED` first, then `RISK`, then `UNKNOWN`; sections without findings are omitted. Inside a section, findings are grouped by rule, rules in alphabetical order. A rule block has a header with the finding count, one line per finding and the remediation once. The output is deterministic: the same findings and snapshot time give byte-identical output.

```text
draincheck - preflight maintenance analysis
Timestamp: 2026-10-14T09:30:00Z

=== FINDINGS SUMMARY ===
  BLOCKED: 1
  RISK:    0
  UNKNOWN: 0

=== BLOCKED (1) ===

[PDB_DISRUPTION_BLOCKED] 1 finding
  PodDisruptionBudget/billing/payments-api-pdb: PodDisruptionBudget billing/payments-api-pdb allows 0 disruptions (3 healthy, 3 desired) and selects 2 pods on 2 target nodes.
    Verify:
      kubectl get pdb -n billing payments-api-pdb
      kubectl get pdb -n billing payments-api-pdb -o yaml

  => Why: Eviction of the pods it selects is refused, and kubectl drain retries a refused eviction until --timeout, which is infinite by default, so it waits and does not complete.
  => Remediation: Confirm with `kubectl get pdb -n <namespace> <name>` (ALLOWED DISRUPTIONS is 0) and `kubectl describe pdb -n <namespace> <name>` (selector, current and desired). Then, safest first: bring the selected pods to Ready, by adding replicas or fixing the ones that are not, until the budget allows a disruption; or, if the budget is stricter than the workload needs, relax minAvailable/maxUnavailable. Do this before draining: the drain only waits.

This report describes the observed cluster state at 2026-10-14T09:30:00Z and does not guarantee execution success. Cluster state may drift immediately after analysis.
```

- Every remediation names the read-only `kubectl` command that confirms the finding (`get`, `describe` or `auth can-i`, with `<namespace>`, `<name>` and similar placeholders taken from the resource of the finding), then the action, safest first. The standard is in [RULES.md](RULES.md#advice-standard).
- A `Verify:` block under a finding lists the read-only commands that confirm it, one per line, with the names of that finding filled in (`kubectl get pdb -n billing payments-api-pdb`). The compact layout prints it for `BLOCKED` and `UNKNOWN` findings only, to keep a long `RISK` list short; `--verbose` prints it for every finding. The same commands are the `verify` array in the JSON report. draincheck never runs them (#130).
- The advice of a case follows a blank line, and both its `Why` and its remediation start with `=>`, so they stand apart from the findings above it.
- Every rule works in cases: a case is one situation of a rule, such as a DaemonSet pod or a static pod for `POD_OWNERSHIP`. Each case gives one `=> Why:` line, a single sentence with the consequence for the drain, right above its remediation. It is printed once per case, not per finding, and the finding line keeps only the facts: `  Why: kubectl drain refuses DaemonSet pods without --ignore-daemonsets and never evicts them.` followed by `  => Remediation: ...`. When a rule has several cases, each names its resources: `=> Why (DaemonSet/a/ds-1, DaemonSet/a/ds-2): ...` and the remediation below it. The text of a case is written once per rule, not once per finding (#186).
- Findings of one case share its advice and print it once. A rule with several cases in the report (for example `POD_OWNERSHIP` for DaemonSet versus static pods) prints the advice of each once, with the resources it applies to: `=> Why (DaemonSet/a/ds-1, DaemonSet/a/ds-2): ...` and the remediation below it.
- When a workload has findings from two or more rules, a `=== WORKLOADS UNDER SEVERAL RULES (N) ===` section right after the summary (and before the drain flags section) lists it with the rules that fired, one row per workload, columns aligned: `Deployment/shop/cart    MISSING_RESOURCE_REQUESTS, POD_LOCAL_STORAGE, SINGLE_REPLICA_WORKLOAD`. Rows are ranked by the number of rules, most first, then by name; rule IDs are sorted inside a row. Only workloads count (a pod with no controller counts when two rules fire on it); nodes, namespaces and PodDisruptionBudgets do not, and a workload under one rule is not listed. The compact layout stops after 5 rows with `... and M more`; `--verbose` prints every row. With no such workload the section is left out. The findings below and the JSON are unchanged (#183).
- When a drain flag is missing, a `=== KUBECTL DRAIN FLAGS ===` section between the summary and the findings names it in one line, for example `kubectl drain will refuse without: --ignore-daemonsets --delete-emptydir-data`. The flags come from the `BLOCKED` findings: `--ignore-daemonsets` from a DaemonSet pod, `--delete-emptydir-data` from a pod with an `emptyDir` volume and `--force` from a pod with no controller, always in that order. A flag you passed is never named, because passing it lifts the finding. The line is derived from the report, not a guarantee: run again with the flags to see what is left. With `--disable-eviction` the section also says once that pods are deleted, not evicted, and PodDisruptionBudgets are not consulted. With nothing to say the section is left out.
- Long lists are collapsed after 5 entries and end in `... and M more`. A rule with more than 5 findings also says in its header what it covers, such as `[RULE] 35 findings in 4 namespaces, first 5 shown`, because the 5 shown are only the first in sort order. Findings without a namespace (a node, for instance) are not counted as a namespace; when none has one, the line is just the count. A rule that is not collapsed and `--verbose` keep the plain `N findings` header, and the JSON is unchanged. A line at the end of the report says when anything was collapsed. `--verbose` prints every finding.
- `--verbose` prints one block per finding with its description, the `Why` of its case (when it has one) and its remediation:

```text
[POD_OWNERSHIP] DaemonSet/monitoring/agent
  DaemonSet monitoring/agent has 2 pods on 2 target nodes.
  Why: kubectl drain refuses DaemonSet pods without --ignore-daemonsets and never evicts them.
  Remediation: Confirm with `kubectl get daemonset -n <namespace> <name>` and `kubectl get pods -A --field-selector spec.nodeName=<node> -o wide`. Then drain with --ignore-daemonsets; DaemonSet pods stay until the node itself goes down. If the DaemonSet is not found, its pods are orphans, which kubectl drain treats differently.
```

- `Timestamp` is when the cluster snapshot was taken (RFC 3339, UTC), not when the report was printed. The closing disclaimer is mandatory and is always the last line.
- With no findings the report says `No findings reported.` That is not a guarantee that the drain will succeed; there is no `SAFE` status.
- The cluster name and the target node list are *planned*.
- The layout is meant for people. Use `--output json` in scripts and CI.

## JSON output

`--output json` writes the document below to stdout. Errors go to stderr, so stdout is always either a complete document or empty.

```json
{
  "schema_version": "v1",
  "generated_at": "2026-10-14T09:30:00Z",
  "disclaimer": "This report describes the observed cluster state at 2026-10-14T09:30:00Z and does not guarantee execution success. Cluster state may drift immediately after analysis.",
  "drain_flags": {
    "missing": [],
    "eviction_disabled": false
  },
  "findings": [
    {
      "rule_id": "PDB_DISRUPTION_BLOCKED",
      "severity": "BLOCKED",
      "resource": "PodDisruptionBudget/billing/payments-api-pdb",
      "evidence": {
        "namespace": "billing",
        "name": "payments-api-pdb",
        "current_healthy": 3,
        "desired_healthy": 3,
        "disruptions_allowed": 0,
        "nodes": ["worker-02", "worker-03"],
        "pods": [
          { "namespace": "billing", "name": "payments-api-0", "node": "worker-02" },
          { "namespace": "billing", "name": "payments-api-1", "node": "worker-03" }
        ]
      },
      "case": "budget_at_zero",
      "description": "...",
      "verify": [
        "kubectl get pdb -n billing payments-api-pdb",
        "kubectl get pdb -n billing payments-api-pdb -o yaml"
      ]
    }
  ]
}
```

- `schema_version` is `"v1"`. Any change to the document shape is a deliberate, reviewed change, pinned by the golden file `testdata/report/json-v1.golden.json`.
- `drain_flags` is always present. `missing` lists the `kubectl drain` flags that the `BLOCKED` findings show are still needed (`--ignore-daemonsets`, `--delete-emptydir-data`, `--force`, in that order), and is an empty array when none is. `eviction_disabled` is `true` when `--disable-eviction` was given. Added after 0.1.0; it is a new field, so a parser of the 0.1.0 document keeps working.
- `findings` is always an array, empty when there are none. It is sorted by namespace, kind, name, rule ID and severity, so the same findings and snapshot time give byte-identical output.
- `resource` is `Kind/namespace/name`, or `Kind/name` for cluster-scoped objects.
- `evidence` is a typed object whose shape depends on `rule_id` (see *Rules*); it is `null` when a rule has none. `PDB_DISRUPTION_BLOCKED` has two shapes: one budget for `BLOCKED`, and the budgets of one operator for `UNKNOWN`.
- `case` names the situation of the rule a finding belongs to, for example `daemonset` or `static_pod` for `POD_OWNERSHIP`. The list of cases of each rule is in [RULES.md](RULES.md). **Breaking, after 0.1.0:** a finding has no `remediation`, no tip and no explanation of why it matters any more; its `description` holds the facts only (numbers and names). That text is the same for every finding of a case, so it is written once and only the text report prints it. A script that read `remediation` or the reason in `description` must read `case` instead; the commands to confirm a finding are in the text report (#186).
- `verify` is an array of read-only `kubectl` commands that confirm the finding, with its names filled in, each one plain command line (`kubectl get`, `kubectl describe` or `kubectl auth can-i`, no pipe or redirect) that a script can run as it is. Every finding of every rule has at least one. It is advice: draincheck never runs a command, and one can need a permission that draincheck's own role does not have, because it runs as you. It is left out of a finding that has none. **Additive, after 0.2.0:** `schema_version` stays `"v1"`, a new field, so a consumer that ignores unknown fields keeps working (#130).
- `generated_at` is the time the cluster snapshot was taken (RFC 3339, UTC), not the time the document was written, so the same snapshot always gives the same bytes.
- `disclaimer` is the mandatory statement that the report does not guarantee execution success. It names the same timestamp.

## JSON recipes

For ready-to-use `jq` queries and their exact output against the v1 golden report, see [JSON report recipes](RECIPES.md).

## Rules

Rules are implemented in `internal/analyzer` and all of them run on every invocation. How each rule keeps its noise down (false-positive cases, downgrades, grouping) is recorded in [RULES.md](RULES.md).

### `PDB_DISRUPTION_BLOCKED`

Severity: `BLOCKED`; `UNKNOWN` for budgets managed by an operator (below).

Raised for a PodDisruptionBudget with `status.disruptionsAllowed == 0` that selects pods on the target nodes, so the eviction API will refuse to evict them. Findings are grouped by budget: ten replicas behind one PDB are one finding, not ten.

- **Resource:** the PDB (`PodDisruptionBudget/<namespace>/<name>`), one finding per PDB.
- **Description:** states the numbers once (healthy, desired, 0 allowed) and how many pods on how many target nodes are affected, and that `kubectl drain` retries a refused eviction until `--timeout` (infinite by default).
- **Evidence:** the PDB `namespace` and `name`, `current_healthy`, `desired_healthy` and `disruptions_allowed`, then `nodes` (the target nodes the selected pods run on, sorted) and `pods`, each with its `namespace`, `name` and `node`, sorted by namespace and name. Every selected pod is listed, so grouping hides nothing.
- Only pods scheduled on a target node count. Pods in phase `Succeeded`, `Failed` or `Pending` and pods that are already terminating are skipped, since the eviction API deletes them without consulting a budget. DaemonSet-managed pods and static (mirror) pods are skipped, since `kubectl drain` does not evict them; they stay visible through `POD_OWNERSHIP`. A PDB that selects only such pods gives no finding.
- **Unhealthy pods.** A pod that is not Ready is evicted past its budget with `unhealthyPodEvictionPolicy: AlwaysAllow`, and with `IfHealthyBudget` (the default when the field is unset) while `currentHealthy >= desiredHealthy` and `desiredHealthy > 0`. Such a pod is not counted as blocked; the JSON `evidence` lists it as `evictable_unhealthy_pods`, apart from `pods`, and a PDB left with no pod it can refuse gives no finding. With an unhealthy budget (`currentHealthy < desiredHealthy`) under `IfHealthyBudget` the pod is still refused: the finding stays `BLOCKED` and the description says the budget itself is unhealthy. The `evidence` also carries `unhealthy_pod_eviction_policy` when the field is set.
- A PDB whose `unhealthyPodEvictionPolicy` is a value draincheck does not know is reported as `UNKNOWN`, not guessed.
- A PDB with an empty selector (`{}`) selects every pod in its namespace; one with no selector selects none.
- A PDB whose selector is invalid is skipped.
- A PDB that selects a pod together with another PDB is not reported here: `PDB_OVERLAPPING_SELECTORS` reports the pod, and the numbers of the budgets can be out of date.
- A PDB whose status is stale is not reported here: `PDB_STALE_STATUS` reports it as `UNKNOWN`, because its numbers cannot be trusted.
- A PDB that can never allow a disruption (`desiredHealthy` not below `expectedPods`) is not reported here: `PDB_UNSATISFIABLE` reports it. This rule keeps the budgets at 0 that may clear by themselves.
- A budget that allows some disruptions but fewer than the batch causes is `PDB_BATCH_EXCEEDS_BUDGET`, not reported here.

**Budgets managed by an operator.** A budget that selects a pod controlled by a custom resource is `UNKNOWN`, not `BLOCKED`. A pod is controlled by a custom resource when the API group of its controller is not the core group, `apps` or `batch`. An operator can create and remove such a budget itself, so whether the drain stalls depends on operator state draincheck cannot see. Pods controlled by a Deployment, StatefulSet, Job or ReplicationController keep their budget `BLOCKED`; a budget over pods of both kinds is `UNKNOWN`. Only selected pods on the target nodes count, so an operator pod on another node does not change the answer.

- **Resource:** the namespace (`Namespace/<name>`), one finding per operator and namespace.
- **Evidence:** `managed_by` (the operator's `api_group` and `kind`), `namespace` and `pdbs`. `pdbs` lists the budgets sorted by name, each with the fields described above: `namespace`, `name`, the three numbers, `nodes` and `pods`. A budget over pods of several custom resources is listed under the first by API group, then kind.
- **Description:** names the operator, says how many budgets it manages in the namespace, and how many pods on how many target nodes they cover.
- **Remediation:** names the operator, gives the commands that show the budgets and who manages them, says to check its drain documentation and the health of what it protects, and not to relax `minAvailable`, because the operator may recreate the budget. A few operators add a sentence of their own; every other operator gets the general text.
- It is `UNKNOWN`, so it makes the run exit `1` only with `--fail-on any`.

### `PDB_OVERLAPPING_SELECTORS`

Severity: `BLOCKED`.

Raised for a pod on a target node when more than one PodDisruptionBudget in the same namespace selects it. The eviction API does not support a pod covered by several budgets and refuses the eviction, regardless of how many disruptions each budget allows. `kubectl drain` reports that error for the pod at once and does not retry it.

- **Resource:** the pod (`Pod/<namespace>/<name>`), one finding per pod.
- **Evidence:** the `namespace`, the `pdbs` that select the pod, sorted by name, and `budgets`: the same budgets in the same order, each with `name`, `current_healthy`, `desired_healthy` and `disruptions_allowed` as the status reports them. The disruption controller chooses one of the budgets arbitrarily when a pod changes, and the others were seen to keep numbers from an earlier sync, so these numbers can be out of date (for example `0` healthy while every pod is Ready). They are listed so nothing is hidden, and the finding says so.
- A budget that selects a pod together with another budget is not reported by `PDB_DISRUPTION_BLOCKED` or `PDB_BATCH_EXCEEDS_BUDGET`: this finding reports the pod, and the numbers of those budgets are not read. Run draincheck again once the budgets no longer overlap.
- Only pods scheduled on a target node count. Pods in phase `Succeeded`, `Failed` or `Pending` and pods that are already terminating are skipped, since eviction does not consult budgets for them. So are DaemonSet-managed pods and static (mirror) pods, which `kubectl drain` never evicts. They stay visible through `POD_OWNERSHIP`.
- An empty selector (`{}`) selects every pod in its namespace, so it overlaps with any other budget there; one with no selector selects none.
- A PDB whose selector is invalid is skipped.

### `PDB_UNSATISFIABLE`

Severity: `BLOCKED`.

Raised for a PodDisruptionBudget that can never allow a disruption while it selects pods on the target nodes: `status.desiredHealthy` is not below `status.expectedPods`, which is `minAvailable` at or above the replica count, or `maxUnavailable: 0`. However healthy the workload is, the eviction API refuses the pods, and `kubectl drain` retries a refused eviction until `--timeout` (infinite by default), so it waits and never completes. Only a change to the budget or to the replica count clears it, which is the difference from `PDB_DISRUPTION_BLOCKED`, where waiting or fixing a pod can.

- **Resource:** the PDB, one finding per PDB.
- **Description:** the numbers (needed healthy, expected pods), why (`minAvailable`, or `maxUnavailable: 0`, which is often deliberate and said to be), and how many pods on how many target nodes are affected.
- **Evidence:** `namespace`, `name`, `expected_pods`, `desired_healthy`, `min_available` and `max_unavailable` as configured (the unset one is omitted), `nodes` and `pods` (each with `namespace`, `name` and `node`).
- A budget is reported by exactly one of `PDB_UNSATISFIABLE` and `PDB_DISRUPTION_BLOCKED`. The rule ID a budget reports changes from `PDB_DISRUPTION_BLOCKED` to this one when it can never allow a disruption.
- Pods are selected as for `PDB_DISRUPTION_BLOCKED`; with `--disable-eviction` nothing is reported. A stale, failed, operator-managed, overlapping or unknown-policy budget is left to the rule that reports that state.
- Needs no access beyond `PDB_DISRUPTION_BLOCKED` (see *Cluster access*).

### `PDB_BATCH_EXCEEDS_BUDGET`

Raised as `RISK` for a PodDisruptionBudget with `status.disruptionsAllowed > 0` when the pods it selects on **all** target nodes together are more than it allows at once. `kubectl drain` works through nodes one after another and a server dry run sees each node fit; draincheck adds the pods of every target node that share a budget. With a disruption allowed the first eviction succeeds, its replacement restores the budget once it is Ready, and the drain proceeds in steps: it waits, it does not stall. A budget at 0 is the stall case and stays `BLOCKED` under `PDB_DISRUPTION_BLOCKED`, so one budget is never in both.

- **Resource:** the PDB (`PodDisruptionBudget/<namespace>/<name>`), one finding per PDB.
- **Description:** states how many pods on how many target nodes the PDB selects, how many disruptions it allows at once, and that the drain waits for replacements.
- **Evidence:** the same fields as `PDB_DISRUPTION_BLOCKED` (`nodes` and `pods` included) plus `pods_to_evict`, the number of pods the batch evicts.
- The pods counted are the same as for `PDB_DISRUPTION_BLOCKED`: only pods on a target node, without pods that bypass every budget, DaemonSet-managed and static pods, and without unhealthy pods the eviction API lets past the budget (they do not use it up).
- A stale budget (`PDB_STALE_STATUS`), a budget whose controller failed (`PDB_SYNC_FAILED`), a budget that overlaps another (`PDB_OVERLAPPING_SELECTORS`) and a budget over pods controlled by an operator are not reported here: their numbers say nothing reliable.
- A budget whose `unhealthyPodEvictionPolicy` is a value draincheck does not know is not reported here.
- It is `RISK`, so it makes the run exit `1` only with `--fail-on risk` or `any`.

### `PDB_STALE_STATUS`

Severity: `UNKNOWN`.

Raised for a PodDisruptionBudget whose `status.observedGeneration` differs from `metadata.generation` while it selects pods on the target nodes. The status of such a budget describes an older spec, so its numbers, `disruptionsAllowed` included, cannot be trusted, and draincheck cannot say whether the drain will be refused. The finding replaces the `PDB_DISRUPTION_BLOCKED` one for the same budget. It is `UNKNOWN`, so it makes the run exit `1` only with `--fail-on any`.

- **Resource:** the PDB (`PodDisruptionBudget/<namespace>/<name>`), one finding per PDB.
- **Description:** states `status.observedGeneration` and `metadata.generation`, and how many pods on how many target nodes are affected.
- **Evidence:** the same fields as `PDB_DISRUPTION_BLOCKED` (the numbers as last reported, `nodes` and `pods`) plus `observed_generation` and `generation`.
- A stale PDB is reported whatever its status allows, since an out-of-date number that allows a disruption cannot be trusted either.
- The pods counted are the same as for `PDB_DISRUPTION_BLOCKED`: only pods on a target node, without finished, DaemonSet-managed and static pods. A stale PDB that selects only such pods gives no finding.
- A PDB with the `SyncFailed` condition is not reported here; `PDB_SYNC_FAILED` reports it.
- A PDB whose status is only briefly behind (right after its spec was edited) clears up once the disruption controller catches up; run draincheck again. One that stays stale points to an unhealthy kube-controller-manager.
- Reporting a PDB whose selector matches no pod at all (probably a typo) is *planned*.

### `PDB_SYNC_FAILED`

Severity: `UNKNOWN`.

Raised for a PodDisruptionBudget whose `DisruptionAllowed` condition has the reason `SyncFailed` while it selects pods on the target nodes. The disruption controller could not compute the budget, for example because the owner of the pods has no scale subresource. It then records that no disruption is allowed, which says nothing about the real budget, so draincheck cannot say whether the drain will be refused. The finding replaces the `PDB_DISRUPTION_BLOCKED` one for the same budget. It is `UNKNOWN`, so it makes the run exit `1` only with `--fail-on any`.

- **Resource:** the PDB (`PodDisruptionBudget/<namespace>/<name>`), one finding per PDB.
- **Description:** names the error the controller recorded, and how many pods on how many target nodes are affected.
- **Evidence:** the same fields as `PDB_DISRUPTION_BLOCKED` (the numbers as last reported, `nodes` and `pods`) plus `reason` (`SyncFailed`) and `message` (the condition message, empty when the controller gave none).
- A failed PDB is reported whatever its status allows, since the numbers cannot be trusted either way.
- A PDB that is stale as well is reported here and not by `PDB_STALE_STATUS`, so one budget is one finding and it names the cause. The disruption controller does not set `status.observedGeneration` for a budget it fails on, so a failed budget looks stale; waiting would not help it.
- A budget at 0 with the reason `InsufficientPods` is a plain budget at 0 (`PDB_DISRUPTION_BLOCKED`), not a failure.
- The pods counted are the same as for `PDB_DISRUPTION_BLOCKED`: only pods on a target node, without finished, DaemonSet-managed and static pods.

### `NODE_NOT_SCHEDULABLE`

Severity: `RISK`.

Raised when the drain moves pods and some nodes that stay up cannot take them: a node outside the target set that is cordoned (`spec.unschedulable`) or whose `Ready` condition is `False` or `Unknown`. The drain itself completes, but the evicted pods have fewer places to land than the node count suggests. It is `RISK`, so it makes the run exit `1` only with `--fail-on risk` or `any`.

- **Resource:** `Node/<names>`, the affected nodes sorted and joined by commas. One finding covers all of them, since the cause is one.
- **Description:** how many of the remaining nodes cannot take pods and why each cannot (`cordoned`, `not Ready`, or `cordoned and not Ready`), and how many pods move and at most how many nodes they can land on (taints and capacity are not checked, so the real number can be smaller).
- **Evidence:** `pods_to_move`, `remaining_nodes` (every node outside the target set, whatever its state) and `nodes`, each with `name`, `cordoned` and `ready_status` (`True`, `False` or `Unknown`; omitted when the node reports no `Ready` condition).
- It fires only when at least one pod on a target node moves: a pod that `kubectl drain` evicts and a controller recreates. DaemonSet pods, static pods, finished pods, pods that are already terminating and pods with no controller need no new home, so a cordoned spare node does not matter for a drain that moves none.
- A target node that is already cordoned is not reported. `kubectl drain` cordons the targets itself and prints `already cordoned`.
- A node that reports no `Ready` condition is not flagged for readiness; real nodes always report one.
- Taints, resource pressure and capacity are not looked at here. Placement and capacity rules are *planned*.

### `NO_REMAINING_NODES`

Severity: `RISK`.

Raised when the drain moves pods and no node is left that takes them: every node outside the target set is cordoned (`spec.unschedulable`), has a `Ready` condition of `False` or `Unknown`, or carries a `NoSchedule` or `NoExecute` taint that none of the moving pods tolerates (a tainted control plane, for example), or all nodes are targets. The drain itself completes, but the evicted pods are recreated by their controllers and stay `Pending` until a node can take them, so the workloads are down. It is `RISK`, so it makes the run exit `1` only with `--fail-on risk` or `any`.

- **Resource:** `Node/<names>`, the target nodes sorted and joined by commas. One finding for the run.
- **Description:** how many of the nodes are targets, how many pods move, that they stay `Pending` and that `kubectl drain` completes.
- **Evidence:** `pods_to_move`, `target_nodes`, `total_nodes` and `remaining_schedulable` (always `0`). When a taint rules out a Ready node, `tainted_nodes` lists it with the `key` and `effect` of the taints; the description names them too.
- It fires only when at least one pod on a target node moves, counted as for `NODE_NOT_SCHEDULABLE`: DaemonSet pods, static pods, finished pods, pods that are already terminating and pods with no controller need no new home.
- When the nodes left exist but are all cordoned or not `Ready`, `NODE_NOT_SCHEDULABLE` is reported too and names them.
- A node that reports no `Ready` condition counts as room.
- Taints are judged as the scheduler does (`Equal` and `Exists`, empty key or effect, `tolerationSeconds` ignored; `PreferNoSchedule` never removes room). The rule is silent as soon as one moving pod can land on one node left; room for some pods and none for others is `WORKLOAD_UNTOLERATED_TAINTS`. Affinity, selectors and capacity are not looked at, so a finding-free run does not promise the pods fit.

### `TARGET_NODE_NOT_READY`

Severity: `RISK`.

Raised for a target node whose `Ready` condition is `False` or `Unknown` while it has pods the drain waits for. Without a working kubelet nothing confirms that an evicted pod has stopped, so it can stay `Terminating` and `kubectl drain` waits until its `--timeout`. It is `RISK`, so it makes the run exit `1` only with `--fail-on risk` or `any`.

- **Resource:** `Node/<name>`. One finding per target node.
- **Description:** the node, the Ready status and reason, how many pods the drain waits for and how many of them are already terminating.
- **Evidence:** `node`, `ready_status`, `reason` (omitted when empty), `pods_waiting` and `pods_terminating`.
- `Unknown` means the kubelet stopped reporting. `False` means it reports the node as not Ready; a stopped runtime or missing network configuration still leaves pods `Terminating`, and the text says so.
- Silent for a node with no `Ready` condition and for one with nothing to wait for: DaemonSet, static and finished pods, pods with `terminationGracePeriodSeconds: 0` that are not yet terminating, and pods `--pod-selector` leaves out.
- Cordoning the node does not change the finding.

### `WORKLOAD_UNTOLERATED_TAINTS`

Severity: `RISK`.

Raised for a workload none of whose evicted pods can land on a node left, because of taints, while pods of other workloads can (a tainted control plane is the usual case). The drain itself completes, but the workload's controller recreates the pods and they stay `Pending`. It is `RISK`, so it makes the run exit `1` only with `--fail-on risk` or `any`.

- **Resource:** the owning workload (`Deployment`, `StatefulSet`, ...). One finding per workload.
- **Description:** the workload, how many of its pods move, and each node left with the taints that rule the workload out.
- **Evidence:** `owner_kind`, `owner_name`, `pods` (`name`, `node`), `remaining_nodes` and `tainted_nodes` (`name`, `taints` with `key` and `effect`).
- Silent when no moving pod can land anywhere (`NO_REMAINING_NODES` states that for the run) and when no node is left at all.
- Pods are counted as for `NO_REMAINING_NODES`. Taints are judged as the scheduler does. Silent when the workload's labels rule out every node left too (a toleration would not help); labels alone are `WORKLOAD_UNMATCHED_NODE_LABELS`. Capacity is not looked at, so the room that is left may still not fit the pods.

### `WORKLOAD_UNMATCHED_NODE_LABELS`

Severity: `RISK`.

Raised for a workload none of whose evicted pods can land on a node left, because the labels of every node left rule them out (a `nodeSelector` or a required node affinity), while taints leave a node open. The drain itself completes, but the workload's controller recreates the pods and they stay `Pending`. It is `RISK`, so it makes the run exit `1` only with `--fail-on risk` or `any`.

- **Resource:** the owning workload (`Deployment`, `StatefulSet`, ...). One finding per workload.
- **Description:** the workload, how many of its pods move, and each node left with the requirement the workload does not meet and what the node has (for example `nodeSelector disktype=ssd, node has disktype=hdd`).
- **Evidence:** `owner_kind`, `owner_name`, `pods` (`name`, `node`), `remaining_nodes` and `mismatched_nodes` (`name`, `mismatches` with `source`, `key`, `operator`, `values`, `node_has_key` and `node_value`).
- Only required constraints count; a preferred affinity never rules a node out. A constraint draincheck cannot evaluate counts as open, so nothing is reported on a guess.
- Silent when taints rule out every node left too (labels and taints together are `WORKLOAD_PLACEMENT_COMBINED`), when no node is left at all and when no pod moves. A workload is judged as a whole: one pod that fits keeps it out.
- Pods are counted as for `NO_REMAINING_NODES`. Capacity, volumes, topology spread and pod anti-affinity are not looked at, so the room that is left may still not fit the pods.

### `WORKLOAD_PLACEMENT_COMBINED`

Severity: `RISK`.

Raised for a workload none of whose evicted pods can land on a node left, where taints alone or labels alone do not explain it: taints rule out some nodes and the workload's `nodeSelector` or required node affinity the others, or each rules out every node. Fixing one cause is not enough. The drain itself completes, but the workload's controller recreates the pods and they stay `Pending`. It is `RISK`, so it makes the run exit `1` only with `--fail-on risk` or `any`.

- **Resource:** the owning workload (`Deployment`, `StatefulSet`, ...). One finding per workload.
- **Description:** the workload, how many of its pods move, and each node left with every taint and every label requirement that rules the workload out (for example `gpu (taint dedicated:NoSchedule), plain (nodeSelector disktype=ssd, node has disktype=hdd)`).
- **Evidence:** `owner_kind`, `owner_name`, `pods` (`name`, `node`), `remaining_nodes` and `ruled_out_nodes` (`name`, `taints` with `key` and `effect`, `mismatches` with `source`, `key`, `operator`, `values`, `node_has_key` and `node_value`).
- Taints alone are `WORKLOAD_UNTOLERATED_TAINTS`, labels alone `WORKLOAD_UNMATCHED_NODE_LABELS`; no two of the three report the same workload. It can appear next to `NO_REMAINING_NODES`, which states the run. Silent when no node is left at all and when no pod moves.
- Pods are counted as for `NO_REMAINING_NODES`. Capacity, volumes, topology spread and pod anti-affinity are not looked at, so the room that is left may still not fit the pods.

### `SINGLE_REPLICA_WORKLOAD`

Severity: `RISK`.

Raised when a pod on a target node belongs to a Deployment or StatefulSet that desires one replica. The pod is evicted before its replacement is Ready, so the workload is unavailable in between, even with no PodDisruptionBudget. `kubectl drain` does not warn about it. When no pod of the workload is Ready, on any node, it is already unavailable before the drain: the finding stays, its `case` is `not_ready` instead of `single_replica`, its text says so and a `kubectl describe pod` command is added to `verify`. The drain itself completes, so it is `RISK`; it makes the run exit `1` only with `--fail-on risk` or `any`.

- **Resource:** the Deployment or StatefulSet. One finding per workload.
- **Description:** the workload, its replica count and the node its pod runs on, and that `kubectl drain` does not warn about the downtime.
- **Evidence:** `owner_kind`, `owner_name`, `replicas` and `pods` (each with `namespace`, `name` and `node`, sorted in that order). A rollout in progress can run two pods of a one-replica Deployment; both are listed in one finding.
- The count is the desired one, `spec.replicas` (1 when unset), not the number of live pods.
- Finished pods, DaemonSet pods and static pods are skipped, because `kubectl drain` does not evict them. A pod that is already terminating is skipped too: the drain is not what removes it. A pod whose workload is not in the snapshot is skipped, because its replica count is unknown.
- A HorizontalPodAutoscaler is not looked at: a workload that scales above 1 under load is still reported while it runs one replica. The same holds for an autoscaler that drives one through a HorizontalPodAutoscaler, such as KEDA: only the current `spec.replicas` is read.
- Only Deployments and StatefulSets are read. Pods of another controller with a replica count, such as an Argo Rollout, are not judged by this rule or by `ALL_REPLICAS_ON_TARGETS`, so silence about them says nothing. Reading their count through the `scale` subresource is not implemented.
- Needs `list` on `deployments` and `statefulsets` (see *Cluster access*).

### `ALL_REPLICAS_ON_TARGETS`

Severity: `RISK`.

Raised when a Deployment or StatefulSet desires 2 or more replicas and every Ready pod it has runs on a target node. Drained together, the nodes can take the whole workload down: `kubectl drain` waits for the pods of a node to be deleted, not for their replacements to be Ready, before it drains the next node. Anything that slows the first node (a budget on another workload, slow termination) gives the replacements time, so whether the workload reaches zero Ready pods depends on timing. It is exposed either way, even with no PodDisruptionBudget. A drain of one node of the batch alone would leave replicas elsewhere, which is why only the nodes assessed together show it. `kubectl drain` does not warn about it. The drain itself completes, so it is `RISK`; it makes the run exit `1` only with `--fail-on risk` or `any`.

- **Resource:** the Deployment or StatefulSet. One finding per workload.
- **Description:** the workload, its desired replica count, how many Ready pods it has and the target nodes they run on.
- **Evidence:** `owner_kind`, `owner_name`, `replicas` (desired), `ready_pods`, `nodes` and `pods` (each with `namespace`, `name` and `node`).
- Only Ready pods count. A pod that is not Ready, has finished or is already terminating does not carry the load, so a replica that is still starting on another node does not clear the finding. A workload with no Ready pod on the targets is skipped: the drain does not take it down.
- A workload with one desired replica is left to `SINGLE_REPLICA_WORKLOAD`, so the two never report the same workload.
- A workload whose pods are covered by a PodDisruptionBudget that needs at least one pod healthy (`desiredHealthy` above 0) is skipped: `kubectl drain` waits on the budget instead of evicting every replica, and the `PDB_*` rules report the budget. With `--disable-eviction` no budget is consulted, so none protects.
- Whether the replacements fit on the nodes that stay is not judged; see `NO_REMAINING_NODES` and `WORKLOAD_UNTOLERATED_TAINTS`.
- Needs `list` on `deployments` and `statefulsets` (see *Cluster access*).

### `POD_OWNERSHIP`

Severity: `BLOCKED` or `RISK`, from the drain flags (see the table below and [Drain flags](#drain-flags)).

Raised for pods on a target node whose ownership gives them special `kubectl drain` behaviour. Findings are grouped by cause, so a DaemonSet that runs on many nodes is one finding, not one per pod. The `category` in the evidence says which kind it is:

| Category | One finding per | What drain does |
| --- | --- | --- |
| `DaemonSet` | DaemonSet, covering all its pods on the target nodes | Refused unless `--ignore-daemonsets`; never evicted. `BLOCKED` without the flag; no finding with it. |
| `StaticPod` | Node, covering the API mirrors of kubelet static pods on it (annotation `kubernetes.io/config.mirror`) | Skipped; cannot be rescheduled, stops with the node. Always `RISK`. |
| `Unmanaged` | Pod with no controller | Refused unless `--force`; not recreated once deleted. `BLOCKED` without the flag, `RISK` with it. |
| `OrphanedDaemonSet` | DaemonSet that no longer exists, covering its leftover pods on the target nodes | Refused unless `--force` (also with `--ignore-daemonsets`); then evicted, not recreated. `BLOCKED` without `--force`, `RISK` with it. |

- **Resource:** `DaemonSet/<namespace>/<name>` for DaemonSet pods, `Node/<name>` for static pods and `Pod/<namespace>/<name>` for a pod with no controller.
- **Evidence:** `category`, `nodes` (the nodes the covered pods run on, sorted) and `pods`, each with its `namespace`, `name` and `node`, sorted by namespace and name. A DaemonSet finding also has `owner_kind` and `owner_name`. Every covered pod is listed, so grouping hides nothing.
- Static pods get one finding per node rather than one for the whole drain, because the node is what you choose with `--nodes`. The description names the static pods; the point is to plan around the node outage, since kubectl skips them.
- The severity follows what `kubectl drain` does under the flags you pass to draincheck: `BLOCKED` when it would refuse the pod, nothing when it skips it, `RISK` when `--force` makes it delete a pod that nothing recreates. Run draincheck with the flags you will give `kubectl drain`; without them, a cluster with DaemonSets exits `1` at the default `--fail-on blocked`.
- Only the ownership checks are made here. A pod with no controller that also has an `emptyDir` volume is reported here for its missing controller, and by `POD_LOCAL_STORAGE` for the volume.
- A pod with a controller of kind `DaemonSet` outside the `apps/v1` API group is not a DaemonSet to kubectl, so it is not reported.- Only pods scheduled on a target node count. Pods in phase `Succeeded` or `Failed` are skipped, since `kubectl drain` removes them without further checks. A pod that is already terminating is still reported, unlike in the other rules, because `kubectl drain` applies its DaemonSet, static and unreplicated checks to it too.
- Pods managed by any other controller (Deployment, StatefulSet, Job, ...) are not reported. A pod whose ReplicaSet is missing from the snapshot is treated as managed.
- A pod with a mirror annotation is always `StaticPod`, even though it also has a `Node` owner reference.
- A pod controlled by a DaemonSet that no longer exists is still reported as a DaemonSet pod, since draincheck does not list DaemonSets. `kubectl drain` handles such an orphan differently: it fails with a not-found error, and only `--force` deletes the pod. Handling this case is *planned*.

### `POD_LOCAL_STORAGE`

Severity: `BLOCKED` or `RISK`, from `--delete-emptydir-data` (see [Drain flags](#drain-flags)).

Raised for a pod on a target node with at least one `emptyDir` volume. `kubectl drain` refuses such a pod unless `--delete-emptydir-data` is given, and with the flag it deletes the pod and the data in the volume goes with it. Without the flag the drain stops before it evicts anything, and waiting does not change that, so it is `BLOCKED`; with it the drain completes and the data is lost, so it is `RISK`.

- **Resource:** the owning workload (`Deployment/<namespace>/<name>`, `StatefulSet/...`), or `Pod/<namespace>/<name>` for a pod with no controller. One finding per workload, however many pods and nodes.
- **Evidence:** `owner_kind` and `owner_name` (absent for a pod with no controller), `delete_emptydir_data` (whether the flag was given), `nodes` and `pods`, each with `namespace`, `name`, `node` and `volumes` (the names of its `emptyDir` volumes, sorted).
- Any `emptyDir` counts, whatever its `medium` or `sizeLimit`. Volumes of other kinds (`configMap`, `secret`, `hostPath`, claims) do not.
- Pods that kubectl decides before it looks at volumes are not reported: DaemonSet pods and static pods. Finished pods (`Succeeded`, `Failed`) are not reported either; kubectl removes them without checks. A pod `--pod-selector` does not match is not touched by the drain.
- A pod that is already terminating is `BLOCKED` without the flag, because kubectl refuses it too, and not reported with it, because the drain is not what removes it. A `Pending` pod is the same: it has no data yet.
- A pod with no controller is judged as if `--force` were given, because that refusal is `POD_OWNERSHIP`'s: with `--delete-emptydir-data` alone it is `RISK` here and `BLOCKED` in `POD_OWNERSHIP`.
- Run draincheck with the flags you will give `kubectl drain`; without `--delete-emptydir-data`, a cluster with `emptyDir` pods on a target node exits `1` at the default `--fail-on blocked`.

### `MISSING_RESOURCE_REQUESTS`

Severity: `RISK`.

Raised for a workload with a pod on a target node that has at least one regular container that declares no CPU request or no memory request. The scheduler treats a missing request as zero, so the pod can be placed on a node with no real room for it, and capacity checks cannot account for it.

- **Resource:** the owning workload (for example `Deployment/<namespace>/<name>`, `StatefulSet/...`, `Job/...`, `CronJob/...`), one finding per workload however many replicas are affected. A Job controlled by a CronJob counts as the CronJob, so runs that are active at the same time are one finding; a Job nothing controls stays a Job. Only this rule groups by CronJob: other rules name the Job. A pod with no controller is its own workload (`Pod/<namespace>/<name>`). A pod owned by a ReplicaSet resolves to the Deployment that owns the ReplicaSet.
- **Description:** states how many of the workload's pods on the target nodes are affected, for example `2 of 3 pods of Deployment shop/web`.
- **Evidence:** `owner_kind` and `owner_name` (omitted for a pod with no controller), `pods_on_targets` (the workload's pods on the target nodes that `kubectl drain` would evict, with or without requests) and `pods`. Each entry of `pods` has the pod `name`, its `node` and its `containers`: each container with a missing request, in spec order, with `missing_cpu` and `missing_memory`. Pods are sorted by name. The pod namespace is the namespace of the resource.
- Only pods scheduled on a target node count, in `pods` and in `pods_on_targets`. Pods in phase `Succeeded` or `Failed`, pods that are already terminating, DaemonSet-managed pods and static (mirror) pods are skipped: `kubectl drain` does not evict the last two, and the others need no new home. They stay visible through `POD_OWNERSHIP`.
- Init containers are not inspected.
- A CPU or memory request set at pod level (`spec.resources.requests`) covers every container for that resource.
- Requests are read from the stored pod spec, so values filled in by a LimitRange or an admission webhook count as set.

### `POD_STUCK_TERMINATING`

Severity: `RISK`.

Raised for a pod on a target node that is being deleted and is still there more than one minute after its deadline. The deadline is the pod's `deletionTimestamp`, which already includes the grace period. `kubectl drain` waits for such a pod to disappear and gives up at `--timeout`; a server dry run does not notice (see `COMPARISON.md`).

- **Resource:** the pod (`Pod/<namespace>/<name>`), one finding per pod.
- **Evidence:** `node`, `deadline`, `grace_period_seconds` (the pod's `terminationGracePeriodSeconds`) and `finalizers` (`[]` when there are none). The `case` is `finalizer` when the pod has finalizers and `no_finalizer` when it has none (its kubelet has not confirmed it stopped).
- A pod still inside its grace period or less than a minute past it is not reported. Running DaemonSet pods and static pods (`kubectl drain` skips them) and pods `--pod-selector` leaves out are not reported either. A finished pod (`Succeeded`, `Failed`) is reported, a finished DaemonSet pod too: drain deletes it and waits for it, and a finalizer keeps it.
- The time is the snapshot's, not the clock of the machine that prints the report.

## Cluster access

Read-only. Needs `list` on:

- `nodes`
- `pods` (all namespaces)
- `replicasets` (`apps`, all namespaces)
- `poddisruptionbudgets` (`policy`, all namespaces)
- `deployments`, `statefulsets` and `daemonsets` (`apps`, all namespaces)
- `jobs` and `cronjobs` (`batch`, all namespaces)
- `persistentvolumeclaims` (all namespaces) and `persistentvolumes`

draincheck never cordons, evicts or modifies anything.

[`examples/rbac/`](../examples/rbac) has a `ClusterRole` with exactly these permissions, each with the `list` verb only, and a `ClusterRoleBinding` to adapt. Apply them with `kubectl apply -f examples/rbac/` after replacing the subject. Keep the role and this list in step. A test (`internal/inventory/clientset_collector_rbac_test.go`) fails if the role and the lists the collector makes differ, in either direction; it does not read this list.

## Debug output

`--debug` makes every action draincheck takes visible. Each one writes a line at level `DEBUG` to **stderr**, in `key=value` form, so a debug log shows what draincheck read from the cluster, what it decided and how the run ended. Use it to find out why a run behaved as it did, and attach it when you report a problem.

stdout is not touched. The text or JSON report is byte-for-byte the same with and without `--debug`, so scripts that read stdout keep working. Without `--debug`, nothing is written to stderr except errors. `--debug` does not change the exit code either. If stderr is piped into a command that has already quit, the debug lines are dropped and the run keeps its exit code.

| Message | Written | Fields |
| --- | --- | --- |
| `settings` | when the run starts | `kubeconfig` (the files that are read), `context`, `nodes`, `all_nodes`, `output`, `verbose`, `fail_on`, `ignore_daemonsets`, `delete_emptydir_data`, `force`, `disable_eviction`, `pod_selector` |
| `load kubeconfig` | when the kubeconfig and context are loaded | `server` (host and port only) |
| `load kubeconfig failed` | when the kubeconfig cannot be loaded or the context does not exist | `error` |
| `build client` | when the API client is built | none |
| `build client failed` | when the API client cannot be built | `error` |
| `list` | after each list call to the API server | `resource`, `count`, `duration` |
| `list failed` | when a list call fails | `resource`, `duration`, `error` |
| `resolve target nodes` | when the target nodes are accepted | `requested`, `all`, `targets` |
| `resolve target nodes failed` | when a node does not exist or the cluster has no nodes | `requested`, `all`, `error` |
| `pod selector` | after the target nodes are accepted, only with `--pod-selector` | `selector`, `selected` and `left_out` (pods on the target nodes) |
| `eviction disabled` | after the target nodes are accepted, only with `--disable-eviction` | `budgets_not_consulted` (PodDisruptionBudgets in the cluster; the `PDB_*` rules report nothing) |
| `rule start` and `rule done` | around each rule | `rule`; `findings` on `rule done` |
| `verify commands` | when all rules are done, before `summary` | `findings` (findings that got commands), `commands` (how many in all) |
| `summary` | when all rules are done | `blocked`, `risk`, `unknown`, `fail_on` |
| `drain flags` | after `summary`, before the report is written | `missing` (the drain flags the `BLOCKED` findings still need), `eviction_disabled` |
| `write report` | just before the report is written | `format`, `verbose`, `findings` |
| `finished` | when the run ends, also after an error | `exit_code` |

Example, with the path anonymized and the rule lines shortened:

```text
$ draincheck --nodes worker-1 --debug >report.txt
time=2026-10-18T17:29:41.507Z level=DEBUG msg=settings kubeconfig=[/home/user/.kube/config] context=dev nodes=[worker-1] all_nodes=false output=text verbose=false fail_on=blocked ignore_daemonsets=false delete_emptydir_data=false force=false disable_eviction=false pod_selector=""
time=2026-10-18T17:29:41.510Z level=DEBUG msg="load kubeconfig" server=10.0.0.1:6443
time=2026-10-18T17:29:41.511Z level=DEBUG msg="build client"
time=2026-10-18T17:29:41.514Z level=DEBUG msg=list resource=nodes count=1 duration=4.807574ms
time=2026-10-18T17:29:41.515Z level=DEBUG msg=list resource=pods count=1 duration=1.629527ms
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=replicasets count=0 duration=433.921µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=poddisruptionbudgets count=0 duration=399.377µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=deployments count=0 duration=512.004µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=statefulsets count=0 duration=401.118µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=daemonsets count=0 duration=388.201µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=jobs count=0 duration=389.652µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=cronjobs count=0 duration=377.230µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=persistentvolumeclaims count=0 duration=402.771µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg=list resource=persistentvolumes count=0 duration=365.490µs
time=2026-10-18T17:29:41.516Z level=DEBUG msg="resolve target nodes" requested=[worker-1] all=false targets=[worker-1]
time=2026-10-18T17:29:41.516Z level=DEBUG msg="rule start" rule=PDB_DISRUPTION_BLOCKED
time=2026-10-18T17:29:41.516Z level=DEBUG msg="rule done" rule=PDB_DISRUPTION_BLOCKED findings=0
...
time=2026-10-18T17:29:41.516Z level=DEBUG msg="rule done" rule=POD_OWNERSHIP findings=1
...
time=2026-10-18T17:29:41.516Z level=DEBUG msg="verify commands" findings=1 commands=1
time=2026-10-18T17:29:41.516Z level=DEBUG msg=summary blocked=0 risk=1 unknown=0 fail_on=blocked
time=2026-10-18T17:29:41.516Z level=DEBUG msg="write report" format=text verbose=false findings=1
time=2026-10-18T17:29:41.516Z level=DEBUG msg=finished exit_code=0
```

Debug lines name files, resources, rules and nodes, and give counts. They never contain tokens, client certificates, `Authorization` headers or anything read from the kubeconfig besides its path. The `kubeconfig` field lists the files draincheck reads: the path from `--kubeconfig`, or else the files in `KUBECONFIG`, or else `~/.kube/config`. An empty `context` means the current context of the kubeconfig.

## Exit codes

| Code | Meaning                                                                 |
| ---- | ----------------------------------------------------------------------- |
| `0`  | Analysis completed; no finding at or above the `--fail-on` level.       |
| `1`  | Analysis completed; at least one finding at or above `--fail-on`.       |
| `2`  | draincheck could not complete: bad flags, unreadable kubeconfig, cluster unreachable, unknown node, or the run was stopped with `SIGINT` or `SIGTERM`. [Troubleshooting](#troubleshooting) lists the messages. |

`--fail-on` picks what counts:

| Value     | Exits `1` on                       |
| --------- | ---------------------------------- |
| `blocked` | `BLOCKED` (default)                |
| `risk`    | `BLOCKED` or `RISK`                |
| `any`     | any finding, including `UNKNOWN`   |

A cluster with DaemonSets or pods with no controller on a target node exits `1` at the default level unless you pass `--ignore-daemonsets` and `--force` as you will to `kubectl drain`: `POD_OWNERSHIP` is `BLOCKED` for them, as kubectl refuses them. `RISK` findings such as `PDB_BATCH_EXCEEDS_BUDGET` make the run exit `1` only with `--fail-on risk` or `any`. `UNKNOWN` findings, which are `PDB_STALE_STATUS`, `PDB_SYNC_FAILED` and the operator-managed budgets of `PDB_DISRUPTION_BLOCKED`, make the run exit `1` only with `--fail-on any`.

The report is written before the exit code is decided, so a run that exits `1` still prints every finding.

`--debug` does not change the exit code. The same run ends with the same code with and without it, and the `finished` debug line shows the code the process exits with.

## Troubleshooting

Exit code `2` means draincheck could not complete. It writes `error: <message>` to stderr and no report. Find the message below. Add `--debug` to see which step failed (see [Debug output](#debug-output)).

| Message | What it means | What to do |
| ------- | ------------- | ---------- |
| `error: --nodes is required (comma-separated node names, or '*' for all nodes)` | No target node was given. | Pass `--nodes node-a,node-b`, or `--nodes '*'` for every node. |
| `error: --nodes: '*' cannot be combined with node names` | `*` selects every node, so it cannot be mixed with names. | Use `--nodes '*'` alone, or list the names. Quote the `*` so the shell does not expand it. |
| `error: --nodes: empty node name in list` | The list has an empty entry, such as `a,,b` or a trailing comma. | Remove the extra comma. |
| `error: unexpected argument "<arg>": name the nodes with --nodes ...` | A positional argument was given. A node list with a space in it (`--nodes a, b`) causes this. | Name the nodes with `--nodes`, separated by commas and without spaces. |
| `error: invalid --output "<value>": must be "text" or "json"`, `error: invalid --fail-on "<value>": must be "blocked", "risk" or "any"` | A flag has a value it does not accept. | Use one of the values the message lists. |
| `error: invalid --pod-selector "<value>": ...` | The selector is not a valid label selector. | Fix it; the syntax is the one `kubectl get pods -l` takes. |
| `error: load kubeconfig: stat <path>: no such file or directory` | The file given by `--kubeconfig` (or `KUBECONFIG`) does not exist. | Check the path. Without the flag, draincheck reads `KUBECONFIG`, then `~/.kube/config`. |
| `error: load kubeconfig: context "<name>" does not exist` | `--context` names a context that is not in the kubeconfig. | List the contexts with `kubectl config get-contexts`. |
| `error: collect cluster state: list <resource>: ... Get "https://<server>/...": dial tcp ...: connect: connection refused` (or `i/o timeout`, `no such host`) | The API server cannot be reached from where draincheck runs. | Check that the same kubeconfig works with `kubectl get nodes`, and the VPN or network path to the server. The `list failed` debug line names the resource and the error. There is no request timeout, so an unresponsive server keeps the run waiting until you stop it. |
| `error: collect cluster state: list <resource>: <resource> is forbidden: User "<user>" cannot list resource "<resource>" in API group "<group>" at the cluster scope` | The account in the kubeconfig has no `list` permission on that resource (RBAC). | See [Cluster access](#cluster-access) for the resources and `examples/rbac/` for a read-only role. Run with `--debug`: the `list failed` line has `resource=<resource>`, and the `list` lines before it are the ones that succeeded. A run stops at the first failure, so after granting one resource it can fail on the next. |
| `error: node(s) not found in cluster: <names>` | A name in `--nodes` is not a node of the cluster the kubeconfig points at. | Compare with `kubectl get nodes`. Check the context: the right names on the wrong cluster fail the same way. |
| `error: cluster has no nodes` | `--nodes '*'` was used and the cluster lists no nodes. | Check the context and the account's `list` permission on `nodes`. |

A run stopped with `SIGINT` or `SIGTERM` also exits `2`.

## See also

- [Specification](SPEC.md)
