# Adopters

Quiesce is new. **No production adopters have registered yet.** This file is
kept honest on purpose: we would rather have an empty list than invented logos.

If you use Quiesce in production, staging, or a lab that others can learn from,
please add yourself by opening a pull request. A short paragraph about your
environment and what Quiesce replaced is more useful than a logo.

## How to add yourself

Copy the template below into the table and open a pull request. By submitting,
you confirm that you have permission to name your organization publicly. If you
cannot disclose your employer, you may contribute an anonymized entry (for
example, "a European financial services company").

| Organization | Environment | Since | What it replaced | Link |
| --- | --- | --- | --- | --- |
| _Your organization_ | _Kubernetes distribution, node count, cloud/bare metal_ | _Version_ | _Runbooks, Kured, cron + kubectl, etc._ | _Optional_ |

## Adopter stories wanted

We are especially interested in:

- Clusters where a PodDisruptionBudget repeatedly blocked a drain and Quiesce
  made the failure visible.
- Windows coordinated with Kured, Cluster API, or an OS patch pipeline.
- Very large windows (hundreds of nodes) and how long sequential maintenance
  takes.
- Regulated environments where the `MaintenanceRun` audit trail replaced a
  ticket-based checklist.

Open a discussion in the **Show and tell** category if you would like help
writing an entry.
