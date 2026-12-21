#!/bin/bash
set -eu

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
    echo "  setup        clone atk when missing, on a branch matching this one"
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

# exits unless 'master' in the git checkout in dir $1 is the same commit as 'origin/master'.
# --left-right --count 'print commits only on the left, then only on the right'
require_same_as_origin() {
    local dir="$1"
    git -C "$dir" fetch --quiet origin master
    local ahead behind
    read -r ahead behind < <(git -C "$dir" rev-list --left-right --count master...origin/master)
    if test "$ahead" != "0" || test "$behind" != "0"; then
        echo "ERROR: '$dir' master is $ahead commit(s) ahead of and $behind commit(s) behind 'origin/master', refusing to release"
        exit 1
    fi
}

# puts the atk checkout on a branch named after this checkout's branch, so work on a feature
# branch here has a matching branch in atk. the branch is used when it exists in atk or on
# its 'origin', and is otherwise created from atk's 'master'.
# atk is changed only when it is on 'master' with no uncommitted changes: any other branch was
# chosen on purpose and is left alone.
# --show-current 'print the branch name, nothing when detached'
# --verify --quiet 'exit non-zero, silently, when the ref does not exist'
match_atk_branch() {
    local branch atk_branch
    branch=$(git branch --show-current)
    atk_branch=$(git -C atk branch --show-current)
    if test -z "$branch" || test "$branch" = "$atk_branch"; then
        return 0
    fi
    if test "$atk_branch" != "master"; then
        echo "atk is on branch '$atk_branch', this checkout is on '$branch'"
        return 0
    fi
    if test -n "$(git -C atk status --porcelain)"; then
        echo "WARNING: atk has uncommitted changes, not switching it to branch '$branch'"
        return 0
    fi
    if git -C atk show-ref --verify --quiet "refs/heads/$branch" \
        || git -C atk show-ref --verify --quiet "refs/remotes/origin/$branch"; then
        git -C atk switch --quiet "$branch"
    else
        git -C atk switch --quiet --create "$branch" master
    fi
    echo "atk switched to branch '$branch'"
}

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
    ./manage.sh setup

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
    require_clean_master "atk"
    require_same_as_origin "atk"
    if test -n "$(git cherry -v)"; then
        echo "WARNING: ./ has unpushed commits"
    fi

    sudo systemctl start docker
    sudo modprobe fuse
    docker run \
	   --rm \
	   --device /dev/fuse \
	   -v "$PWD":/app \
	   -w /app \
	   --privileged \
	   strongbox8-builder

    exit 0

elif test "$cmd" = "setup"; then
    # the `go.work` workspace uses this fork of `visualfc/atk`
    if [ ! -d "atk" ]; then
        git clone https://github.com/torkus/atk
    fi
    match_atk_branch
    exit 0

elif test "$cmd" = "test"; then
    ./manage.sh setup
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
            -timeout=60s \
            ./...
        # the GUI again, with the theme editor built in
        xvfb go test \
            -v \
            $race \
            -timeout=60s \
            -tags themeeditor \
            ./ui
    )
    # the atk fork, including the audit of how it builds Tcl scripts
    (
        cd atk
        xvfb go test \
            -v \
            $race \
            -timeout=60s \
            ./...
    )
    # Run Tcl/Tk tests
    echo "Running Tcl/Tk tests..."
    tclsh bw/ui/tcl-tk/tests/run-tests.tcl
    exit 0


elif test "$cmd" = "update-deps"; then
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
