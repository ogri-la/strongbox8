#!/bin/bash
set -eu

# the vulnerability database is always current, only the scanner is pinned.
GOVULNCHECK_VERSION="v1.11.0"

cmd=${1:-}

if test ! "$cmd"; then
    echo "command required"
    echo
    echo "available commands:"
    # alphabetical order
    echo "  build.all    build project from scratch"
    echo "  build.image  build Docker image for releases"
    echo "  build        build project"
    echo "  clean        deletes all generated files"
    echo "  coverage     run tests, then show coverage report"
    echo "  fixtures     build/regenerate test fixtures"
    echo "  lint         run code linter"
    echo "  release      build project for distribution"
    echo "  secaudit     check code and dependencies for known vulnerabilities"
    echo "  test         run tests"
    echo "  update-deps  update project dependencies"
    exit 1
fi

shift
rest=$*

# runs a command that needs an X display. without one, a virtual display is used, large
# enough for the main window so tests driving a pointer are not skipped.
# the virtual display has no window manager, so atk's tests skip what only a window manager does.
# -a 'pick a free display number'
xvfb() {
    if test -z "${DISPLAY:-}"; then
        ATK_TEST_NO_WINDOW_MANAGER=1 xvfb-run -a -s "-screen 0 1280x900x24" "$@"
    else
        "$@"
    fi
}

# exits unless the git checkout in dir $1 is on 'master' with no uncommitted changes or untracked files.
# -C 'run as if git was started in this dir'
# --porcelain 'list modified, staged and untracked files, one per line'
require_clean_master() {
    local dir="$1"
    if [ ! -d "$dir/.git" ]; then
        echo "ERROR: '$dir' is not a git checkout, refusing to release"
        exit 1
    fi
    local branch
    branch=$(git -C "$dir" rev-parse --abbrev-ref HEAD)
    if test "$branch" != "master"; then
        echo "ERROR: '$dir' is on branch '$branch', not 'master', refusing to release"
        exit 1
    fi
    if test -n "$(git -C "$dir" status --porcelain)"; then
        echo "ERROR: '$dir' has uncommitted changes or untracked files, refusing to release"
        git -C "$dir" status --short
        exit 1
    fi
}

# prints the version of Go releases are built with, "1.26.12".
# the Dockerfile is the only place it is set.
release_go_version() {
    local version
    version=$(sed --quiet --regexp-extended 's/^FROM golang:([0-9.]+)-.*/\1/p' Dockerfile)
    if test -z "$version"; then
        echo "ERROR: no 'FROM golang:' version found in ./Dockerfile" >&2
        return 1
    fi
    echo "$version"
}

# checks the code for each platform in a release for known vulnerabilities.
# exits non-zero when one is found in code strongbox calls, including Go's standard library,
# and when a check cannot be completed.
# uses the version of Go releases are built with, not the one installed.
# module paths, not code, are sent to the vulnerability database at https://vuln.go.dev
check_vulnerabilities() (
    GOTOOLCHAIN="go$(release_go_version)"
    # the committed workspace, not one for working on the atk fork, see README.md
    GOWORK="$PWD/go.work"
    export GOTOOLCHAIN GOWORK
    # the scanner runs the first 'go' in $PATH and fails when it is another version, whatever $GOTOOLCHAIN is.
    goroot=$(go env GOROOT)
    PATH="$goroot/bin:$PATH"
    tmp=$(mktemp --directory)
    trap 'rm -rf "$tmp"' EXIT
    # -C 'run outside the workspace'. installed rather than 'go run', which would build it for $GOOS.
    GOBIN="$tmp" go install -C "$tmp" "golang.org/x/vuln/cmd/govulncheck@$GOVULNCHECK_VERSION"

    # -C 'run in this dir', the scanner needs to start in a module. 'bw/...' is the other module.
    # CGO_ENABLED=1 for linux, the atk fork calls Tcl through cgo there and through DLLs on windows.
    declare -A pids
    GOOS=linux CGO_ENABLED=1 "$tmp/govulncheck" -C strongbox ./... bw/... > "$tmp/linux" 2>&1 &
    pids[linux]=$!
    GOOS=windows CGO_ENABLED=0 "$tmp/govulncheck" -C strongbox ./... bw/... > "$tmp/windows" 2>&1 &
    pids[windows]=$!

    failed=0
    for platform in linux windows; do
        result=0
        wait "${pids[$platform]}" || result=$?
        echo "--- $platform, $GOTOOLCHAIN"
        cat "$tmp/$platform"
        if test "$result" != "0"; then
            failed=1
        fi
    done
    return "$failed"
)

if test "$cmd" = ""; then
    exit 1

elif test "$cmd" = "build.all"; then
    # CGO_ENABLED=0 skips CGO and linking against glibc to build static binaries.
    # -a 'build all'
    # -v 'verbose'
    # -tags themeeditor 'include the theme editor, a development tool. releases do not have it'
    ./manage.sh clean
    go build \
        -C strongbox \
        -a \
        -v \
        -tags themeeditor
    echo "wrote ./strongbox/strongbox"
    exit 0

elif test "$cmd" = "build.image"; then
    sudo systemctl start docker
    docker build -f Dockerfile . -t strongbox8-builder

    exit 0    
    
elif test "$cmd" = "build"; then
    ./manage.sh clean
    # -C Change to dir before running the command.
    # -v 'verbose'
    # -tags themeeditor 'include the theme editor, a development tool. releases do not have it'
    go build \
        -C strongbox \
        -v \
        -tags themeeditor
    echo "wrote ./strongbox/strongbox"
    exit 0

elif test "$cmd" = "clean"; then
    # files
    tbd=(
        "strongbox/linux-amd64" "strongbox/linux-amd64.sha256" # generated by 'release'
        "strongbox/strongbox" "strongbox/linux-amd64.sha256" # generated by 'build'
        "bw/coverage.out" "bw/coverage.html" "strongbox/coverage.out" "strongbox/coverage.html" # generated by 'coverage'
        "coverage" "coverage.html"
    )
    for fname in "${tbd[@]}"; do
        if [ -f "$fname" ]; then
            rm -f "$fname"
            echo "deleted file '$fname'"
        fi
    done

    # dirs
    tbd=(
        "strongbox/release" "squashfs-root" "release" "AppDir" # generated by 'release'
        "unit" # generated by 'coverage'
    )
    for dirname in "${tbd[@]}"; do
        if [ -d "$dirname" ]; then
            rm -rf "$dirname"
            echo "deleted directory '$dirname'"
        fi
    done
    exit 0

elif test "$cmd" = "coverage"; then
    mkdir -p ./unit
    # -cover 'enable coverage analysis'
    # -args -test.gocoverdir= 'write binary coverage data to this dir'
    xvfb go test -timeout=120s -cover ./strongbox/... -args -test.gocoverdir="$PWD/unit"
    xvfb go test -timeout=30s -cover ./bw/... -args -test.gocoverdir="$PWD/unit"
    # convert coverage data in 'unit' dir to a textual format
    go tool covdata textfmt -i=unit/ -o coverage
    # generate a html report from textual coverage data
    # -html
    go tool cover -html=coverage -o coverage.html

    # Extract total coverage percentage
    total=$(go tool cover -func=coverage | grep total | awk '{print substr($3, 1, length($3)-1)}')
    threshold=79.0

    echo "---"
    echo "Total: ${total}%"
    echo "Threshold: ${threshold}%"
    echo "---"

    echo "wrote ./unit"
    echo "wrote ./coverage"
    echo "wrote ./coverage.html"

    if (( $(echo "$total < $threshold" | bc -l) )); then
        echo "---"
        echo "Coverage $total% is below threshold of $threshold%"
        exit 1
    fi

    exit 0

elif test "$cmd" = "fixtures"; then
    # generate zip files
    (
        cd strongbox/src/testdata/zipfiles
        rm -f ./*.zip
	# lol: https://stackoverflow.com/questions/3774278/extracting-a-7-zip-file-silently-command-line-option#answer-11629736
	# 'a' add files to archive
	# '-tzip' is '-t{Type}'
	# '-w' set cwd
        7z a -tzip everyaddon--1-2-3.zip -w everyaddon--1-2-3/. | grep 'ing archive'
        7z a -tzip everyaddon--1-2-4.zip -w everyaddon--1-2-4/. | grep 'ing archive'
        7z a -tzip everyaddon--7-8-9.zip -w everyaddon--7-8-9/. | grep 'ing archive'
    )
    exit 0

elif test "$cmd" = "lint"; then
    (cd bw && go fix ./... && go fmt ./... && go mod tidy)
    (cd strongbox && go fix ./... && go fmt ./... && go mod tidy)
    # go install github.com/mgechev/revive@latest
    revive --config ./revive.toml --formatter friendly ./bw/... ./strongbox/...
    exit 0

elif test "$cmd" = "release"; then
    # checked here and not in the container: the container has no credentials to fetch 'origin'.
    require_clean_master "."
    if test -n "$(git cherry -v)"; then
        echo "WARNING: ./ has unpushed commits"
    fi
    check_vulnerabilities

    sudo systemctl start docker
    # the build only writes to $PWD, so it gets none of root's powers over this machine.
    # --cap-drop ALL 'no privileged operations, such as mounting or changing file ownership'
    # --security-opt no-new-privileges 'programs such as sudo cannot regain them'
    docker run \
        --rm \
        --cap-drop ALL \
        --security-opt no-new-privileges \
        --volume "$PWD":/app \
        --workdir /app \
        strongbox8-builder

    exit 0

elif test "$cmd" = "secaudit"; then
    check_vulnerabilities
    exit 0

elif test "$cmd" = "test"; then
    # -race 'detect data races'. checkptr, which -race turns on, is off: the atk fork passes
    # integer handles to C as pointers and fails it before any test runs.
    race="-race -gcflags=all=-d=checkptr=0"
    # -v verbose
    # -timeout applies to each package's whole test binary, not to individual tests.
    # the 'strongbox' main package drives the GUI through whole workflows and needs longer.
    (
        cd strongbox
        xvfb go test \
            -v \
            $race \
            -timeout=120s \
            .
        # every package except the 'strongbox' main package
        go test \
            -v \
            $race \
            -timeout=60s \
            $(go list ./... | grep -v '^strongbox$')
    )
    (
        cd bw
        xvfb go test \
            -v \
            $race \
            -timeout=120s \
            ./...
        # the GUI again, with the theme editor built in
        xvfb go test \
            -v \
            $race \
            -timeout=120s \
            -tags themeeditor \
            ./ui
    )
    # the atk fork, including the audit of how it builds Tcl scripts
    xvfb go test \
        -v \
        $race \
        -timeout=60s \
        github.com/visualfc/atk/...
    # Run Tcl/Tk tests
    echo "Running Tcl/Tk tests..."
    tclsh bw/ui/tcl-tk/tests/run-tests.tcl
    exit 0


elif test "$cmd" = "update-deps"; then
    # the atk fork is pinned to a commit in ./go.work, this moves it to the latest on 'master'.
    # GOPROXY=direct 'ask github, a proxy may not have seen the latest commit yet'
    atk_version=$(GOWORK=off GOPROXY=direct go list -C bw -m -f '{{.Version}}' github.com/torkus/atk@master)
    go work edit -replace="github.com/visualfc/atk=github.com/torkus/atk@$atk_version"
    # -u 'update modules [...] to use newer minor or patch releases when available'
    (
        cd strongbox
        go get -u
        go mod tidy
    )
    (
        cd bw
        go get -u
        go mod tidy
    )
    ./manage.sh build
    exit 0

# ...

fi

echo "unknown command: $cmd"
exit 1
