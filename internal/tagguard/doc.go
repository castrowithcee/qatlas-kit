// Command tagguard decides whether the commit a workflow runs on may receive a version tag.
//
// It is the check of the tag workflow in .github/workflows/tag.yml and reads the check runs of the commit
// from the GitHub API; it never runs a check again. When the tag must not be created it prints a ::error::
// annotation with the detail, writes reason=<reason> to the file named by GITHUB_OUTPUT, for which the
// workflow fails a step named after the reason, and exits non-zero. On success it writes tag=<version>
// there instead.
//
// Input comes from environment variables: VERSION, GITHUB_REF, GITHUB_SHA, GITHUB_REPOSITORY,
// GITHUB_TOKEN and optionally GITHUB_API_URL.
//
// # Always enforced
//
// The version is a plain vX.Y.Z without leading zeros. The ref is refs/heads/main. The tag does not exist
// on the remote. For exactly the commit in GITHUB_SHA, the check "final-check" of GitHub Actions exists, is
// completed and succeeded; when it ran several times, the newest run counts. A missing, running, failed,
// cancelled or skipped check refuses the tag. A check of that name from another app does not count.
//
// # Options
//
// None. The required check, its app and the branch are fixed.
package main
