#!/usr/bin/env bash
set -euo pipefail

readonly REPOSITORY=abstractionsinc/commandment
readonly MODULE="github.com/$REPOSITORY"
readonly REMOTE="${RELEASE_REMOTE:-upstream}"
readonly VERSION="${VERSION:-}"
readonly TAG="refs/tags/$VERSION"

export GOWORK=off
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
unset MAKEFLAGS MFLAGS GNUMAKEFLAGS MAKEFILES MAKEOVERRIDES

fail() {
    printf 'release: %s\n' "$*" >&2
    exit 1
}

require_version() {
    [[ "$VERSION" =~ ^v(0|1)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-([0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*))?$ ]] ||
        fail "invalid version for $MODULE: $VERSION"

    local identifier
    local -a identifiers
    IFS=. read -r -a identifiers <<< "${BASH_REMATCH[5]:-}"
    for identifier in "${identifiers[@]}"; do
        if [[ "$identifier" =~ ^0[0-9]+$ ]]; then
            fail "invalid numeric prerelease identifier: $identifier"
        fi
    done
}

require_repository() {
    local root module fetch push url
    root=$(git rev-parse --show-toplevel)
    module=$(awk '$1 == "module" { print $2 }' go.mod)
    [[ "$root" == "$PWD" && "$module" == "$MODULE" ]] ||
        fail 'run from the Commandment repository root'

    fetch=$(git remote get-url --all "$REMOTE")
    push=$(git remote get-url --push --all "$REMOTE")
    for url in "$fetch" "$push"; do
        case "${url%.git}" in
            "https://github.com/$REPOSITORY"|\
            "git@github.com:$REPOSITORY"|\
            "ssh://git@github.com/$REPOSITORY") ;;
            *) fail "remote $REMOTE must identify $REPOSITORY" ;;
        esac
    done
}

remote_ref() {
    git ls-remote --refs "$REMOTE" "$1" |
        awk -v ref="$1" '$2 == ref { print $1 }'
}

require_candidate() {
    local candidate="$1" branch status head remote_main
    branch=$(git symbolic-ref --quiet --short HEAD)
    status=$(git status --porcelain --untracked-files=all)
    head=$(git rev-parse HEAD)
    remote_main=$(remote_ref refs/heads/main)

    [[ "$branch" == main && -z "$status" ]] ||
        fail 'release requires a clean main checkout'
    [[ "$head" == "$candidate" && "$remote_main" == "$candidate" ]] ||
        fail 'release candidate differs from local or official main'
}

require_unused_tag() {
    local local_tag remote_tag
    local_tag=$(git for-each-ref --format='%(refname)' "$TAG")
    remote_tag=$(remote_ref "$TAG")
    [[ -z "$local_tag" && -z "$remote_tag" ]] ||
        fail "release tag already exists: $VERSION"
}

prepare() {
    local candidate flags
    flags=$(go env GOFLAGS)
    [[ -z "$flags" ]] || fail 'clear GOFLAGS for release qualification'

    candidate=$(git rev-parse HEAD)
    require_candidate "$candidate"
    require_unused_tag
    grep -Fqx "go get $MODULE@$VERSION" README.md ||
        fail 'update README.md installation version'

    printf 'Qualifying %s at %s\n' "$VERSION" "$candidate"
    go version
    go mod tidy -diff
    go mod verify
    # tools.mod contains intentional dependency pins; do not tidy it.
    go mod verify -modfile=tools.mod
    go list -mod=readonly -modfile=tools.mod -m all >/dev/null

    make -j1 GOTOOLCHAIN="$GOTOOLCHAIN" PACKAGE= CASE= \
        lint vet prepare-shell-runtimes test test-race \
        check-clitest-snapshot test-cli-shell-completion

    require_candidate "$candidate"
    require_unused_tag
    git tag -a "$VERSION" "$candidate" -m "Release $VERSION"
    printf 'Prepared %s at %s\n' "$VERSION" "$candidate"
}

verify_tag() {
    local remote_tag
    remote_tag=$(remote_ref "$TAG")
    [[ "$remote_tag" == "$1" ]] || fail 'remote tag differs from local tag'
}

verify_release() {
    local metadata prerelease=false
    [[ "$VERSION" != *-* ]] || prerelease=true
    metadata=$(gh release view "$VERSION" -R "$REPOSITORY" \
        --json tagName,isDraft,isPrerelease \
        --jq '[.tagName, .isDraft, .isPrerelease] | @tsv')
    [[ "$metadata" == "$VERSION"$'\tfalse\t'"$prerelease" ]] ||
        fail 'incorrect GitHub Release metadata'
}

publish() {
    local tag="$1" candidate remote_tag
    command -v gh >/dev/null || fail 'GitHub CLI (gh) is required'
    candidate=$(git rev-parse "$tag^{commit}")
    remote_tag=$(remote_ref "$TAG")
    if [[ -z "$remote_tag" ]]; then
        require_candidate "$candidate"
        git -c "remote.$REMOTE.mirror=false" push --no-follow-tags \
            --recurse-submodules=no "$REMOTE" "$tag:$TAG"
    fi
    verify_tag "$tag"

    local -a options=(--verify-tag --title "$VERSION" --notes "Release $VERSION.")
    if [[ "$VERSION" == *-* ]]; then
        options+=(--prerelease --latest=false)
    fi
    if ! gh release view "$VERSION" -R "$REPOSITORY" >/dev/null 2>&1; then
        gh release create "$VERSION" -R "$REPOSITORY" "${options[@]}"
    fi
    verify_tag "$tag"
    verify_release
    printf 'Published %s\n' "$VERSION"
}

verify_module() (
    local cache
    cache=$(mktemp -d "${TMPDIR:-/tmp}/commandment-release.XXXXXXXX")
    trap 'rm -rf -- "$cache"' EXIT
    cd "$cache"

    export GOENV=off GOFLAGS=
    export GOMODCACHE="$cache/modcache"
    export GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org
    export GOPRIVATE= GONOPROXY= GONOSUMDB= GOINSECURE=

    go mod download "$MODULE@$VERSION" ||
        fail 'public module download failed; retry without changing the tag'
)

verify() {
    verify_tag "$1"
    verify_release
    verify_module
    printf 'Verified %s\n' "$VERSION"
}

case "${1:-}" in
    prepare|publish|verify) ;;
    *) fail 'usage: VERSION=vX.Y.Z scripts/release.sh {prepare|publish|verify}' ;;
esac
require_version
require_repository

if [[ "$1" == prepare ]]; then
    prepare
else
    tag=$(git rev-parse --verify "$TAG^{tag}")
    "$1" "$tag"
fi
