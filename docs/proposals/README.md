# Design proposals

Quiesce uses a lightweight proposal process for changes that are expensive to
reverse or that affect safety:

- the CRD API (new resources, fields, or semantics);
- the run state machine or node lifecycle;
- the default failure and disruption policy;
- RBAC and the security model;
- integrations that change what Quiesce is responsible for.

Small fixes, documentation, tests, and internal refactors do not need a
proposal. Open a pull request instead.

## Process

1. Copy `0000-template.md` to `NNNN-short-title.md` using the next number.
2. Open a pull request that adds the proposal. Keep implementation out of the
   same pull request.
3. Announce it in GitHub Discussions. The proposal is open for at least seven
   days.
4. Maintainers seek lazy consensus. Contested proposals go to a vote under
   [GOVERNANCE.md](../../GOVERNANCE.md).
5. A proposal is accepted when the pull request is merged with the status
   changed to `Accepted`. Implementation can follow in smaller pull requests.
6. Update the status to `Implemented` when the work lands, or `Rejected` /
   `Superseded` with a note explaining why.

## Status values

| Status | Meaning |
| --- | --- |
| `Proposed` | Open for discussion. |
| `Accepted` | Agreed in principle; implementation may be split. |
| `Implemented` | The design is in a released version. |
| `Rejected` | Not pursuing; the reason is recorded. |
| `Superseded` | Replaced by a later proposal; link to it. |

## Index

| Proposal | Status |
| --- | --- |
| _None yet_ | |
