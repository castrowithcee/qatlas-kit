// Command releasebuild writes the assets of a signed release for the Go module in the current directory;
// see the releasebuild package for the archive layout and the checks.
//
//	releasebuild -config release.json -program tool -namespace tool-release \
//		-signature-asset checksums.txt.example.sig \
//		-allowed-signers .github/release-allowed-signers \
//		-releases-url https://github.com/owner/tool/releases -version v1.2.3 -out dist
//
// The source date is SOURCE_DATE_EPOCH or, when that is unset, the commit time of the version tag.
//
// # Building on several machines
//
// Three modes split the build; each prints the names of the files it wrote, one per line. Without them
// the command builds all targets in one run, as above.
//
// With -groups and -config only, the command prints the targets by build machine as one line of JSON,
// an array of objects with the fields runner and targets, and builds nothing:
//
//	[{"runner":"macos-latest","targets":["darwin/arm64"]},{"runner":"ubuntu-latest","targets":["linux/amd64","windows/amd64"]}]
//
// A workflow job matrix takes the array as it is, for example with fromJSON, runs each entry on its runner
// and passes join(matrix.targets, ',') to -targets.
//
// With -targets and a comma separated list of targets such as linux/amd64,linux/arm64, the command builds
// only those targets and writes just their archives to the -out directory. All other flags are required and
// checked as for a full build.
//
// With -part, repeated once for the -out directory of each such build, the command merges the parts into
// the assets of a full build: it checks every archive, then writes the installers, the direct update file
// and checksums.txt itself. The parts are untrusted input and the merge refuses them as the releasebuild
// package describes. -targets and -part cannot be combined.
package main
