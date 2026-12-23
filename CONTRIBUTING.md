# Contributing

Changes follow these conventions. A rule that a test enforces is named here once; the test is the
reference.

## Requesting an extension

First read "Free to choose" in [.qatlas-brain/PROJECT.md](.qatlas-brain/PROJECT.md): it says what an application
does on its own side and when the kit itself changes.

To suggest an extension, open an [issue](https://github.com/castrowithcee/qatlas-kit/issues) before you open a pull
request. Describe what the block should do, which applications need it and why its options, a wrapper or a block
of your own is not enough. The maintainer decides what goes into the kit. Report a vulnerability as
[SECURITY.md](SECURITY.md) says, never as an issue.

## Design

- **Application-neutral names:** No identifier or string names an application that uses the kit.
  `architecture_test.go` enforces this. Names, prefixes, paths, keys, labels, texts and schemas are inputs.
- **No package state:** No package-level variables that change at run time and no `init()`. State lives in
  instances the application creates. Package-level variables are limited to sentinel errors, compiled
  patterns, values fixed at program start and unexported test seams.
- **Injection:** Everything an application chooses reaches the kit through parameters, option structs or
  interfaces. The kit has no defaults that belong to one application.
- **Safe defaults:** The zero value of every option is the safe choice. Security checks cannot be switched
  off. An option for a legitimate variant replaces a check with an equivalent one, never with none.
  Relaxing a check means changing the kit with a reason and tests.
- **Loud, not silent:** An unknown value, a foreign version or a damaged file is an error, never a silent
  default. If a security-relevant state cannot be read, the operation is refused.
- **Dependencies:** A new dependency needs a reason in the pull request and an exact version in `go.mod`.
- **Origin:** Code, data and pictures of other authors keep their license; their origin and license go into
  `THIRD_PARTY_NOTICES.md` in the same pull request.

## Documentation

- Each package documents its purpose, contract and security boundary in English in `doc.go`. Its package
  comment ends with two sections in this order: `# Always enforced` holds the checks, limits and fixed
  defaults that no application can switch off; `# Options` lists every option, one item each, with what it
  changes and its default. A section without content says so in one sentence.
- Comments are English and explain only a non-obvious why.
- A new package adds one line to the package list in `README.md`.
- User documentation states the current contract only; history belongs in Git and release notes.

## Tests

- Every security check has tests of its rejection cases, not only of the success path. This covers
  signatures, archives, channels and peers, file permissions and anything else that refuses input.
- Tests run on Linux, macOS and Windows. Platform-specific code and tests use file name suffixes or
  `//go:build` constraints as in the existing packages; a platform without support returns an error that
  wraps `errors.ErrUnsupported`.
- Test data is clearly invented and contains no secrets, real hosts or personal data.
- Go files, golden files and test scripts keep LF line endings (`.gitattributes`).

## Local checks

Locally, run only the fast checks of the packages you changed, with [just](https://just.systems):

```sh
just deps                                    # downloads the modules; the only command that needs the network
just test-fast ./httpx ./selfupdate          # formatting, vet and the tests of these packages
GOFLAGS=-run=TestName just test-fast ./tui   # ./tui and ./cmd/tuidemo take minutes: name the tests
GOOS=windows go vet ./httpx                  # for platform-dependent code, likewise GOOS=darwin
```

`just test-fast` without packages checks everything except `./tui` and `./cmd/tuidemo`. The full tests run in
CI.

## Platforms and Go version

Supported platforms are Linux, macOS and Windows. The Go version is the `go` directive in `go.mod`, which CI
uses as well.

A pull request runs all tests on Linux. Windows and macOS run them only when it changes a path listed in
`scripts/platform-paths`, and otherwise succeed without a test run. The final check
(`.github/workflows/final-check.yml`) is started by hand and checks all packages on all three platforms; a
version tag requires it on the tagged commit.

## Commits and pull requests

- Every change reaches `main` through a pull request with green required checks. Pull requests are merged with
  a merge commit only, so branches built on an open pull request stay valid after it lands.
- One pull request holds one result. Every commit on its branch reaches `main` unchanged, so each is a
  coherent step with an English message, without fixup or work-in-progress commits. A preparatory
  mechanical refactoring is its own commit.
- The pull request title is the merge commit title in English
  [Conventional Commits](https://www.conventionalcommits.org) form, for example
  `feat: add release archive verification`. Title and body describe the public change. The merge commits
  on `main` (`git log --first-parent`) are the change history the release notes draw on.
- A breaking change before `v1.0.0` is marked with `!` in the type and described in the body, so the
  release notes can name it.
