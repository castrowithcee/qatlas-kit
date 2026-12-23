# Test entry points; every recipe runs through scripts/test-run, which applies the host test budget.
set positional-arguments
set windows-shell := ["bash", "-ec"]

run := "scripts/test-run"

# Packages whose tests test-fast runs on every call, because they run go list, which the Go test cache does not
# see; all others may come from the cache.
export FRESH_PKGS := ". ./scripts"

# Downloads the Go modules; the only recipe that needs the network.
deps:
    @go mod download

# Formatting, vet and the tests of the given packages; stops at the first failure. Without arguments all
# packages except ./tui and ./cmd/tuidemo, whose tests take minutes.
test-fast *args:
    @{{run}} scripts/test-stage fast "$@"

# Formatting, vet and all tests of the given packages, default all.
test *args:
    @{{run}} scripts/test-stage full "$@"

# Runs the test functions that differ from a base (commit or branch) several times each.
test-repeat base count="5":
    @{{run}} scripts/test-repeat "$@"
