# Security policy

Obhijatra is **pre-alpha** and **not yet independently audited**: no outside security review has been done. Please do not use it for real or personal data yet.

## How to report a security problem

Please report security problems **privately**. Do not open a public issue, discussion or pull request about them.

1. Open this repository on GitHub: <https://github.com/obhijatra/obhijatra>.
2. Click the **Security** tab.
3. Click **Report a vulnerability**.
4. Describe the problem, the steps to show it, and what someone could do with it.

This uses GitHub's private vulnerability reporting: only you and the maintainer can see the report until it is resolved.

## What to expect (goals, not guarantees)

| Step | Goal |
|---|---|
| We confirm we have your report | within 7 days |
| We agree with you how serious it is | within 14 days |
| A fix or safe workaround for critical and high problems | within 30 days |
| A fix or safe workaround for medium problems | within 90 days |

The project has a single maintainer, GitHub user `GRU953`. There is no paid bug bounty. With your permission, reporters are thanked by name in the release notes.

## Supported versions

None yet. There are no releases while the project is pre-alpha. Once releases start, security fixes go to the newest release.

## What is already in place

- Every build runs on GitHub's build machines; third-party GitHub Actions are pinned to exact versions (full commit IDs).
- The app may not contain Google or Firebase code, or libraries under licences we cannot use; automatic checks fail the build otherwise.
- Secret scanning with push protection and Dependabot alerts are switched on for this repository.
- An independent security audit is planned before Obhijatra is recommended for sensitive data. Until then every release will say "not yet independently audited".
