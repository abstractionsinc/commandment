#!/usr/bin/env bash
set -euo pipefail

# Publish the Commandment module from the exact, clean main commit.
readonly REPOSITORY='abstractionsinc/commandment'
readonly MODULE='github.com/abstractionsinc/commandment'
readonly REMOTE="${RELEASE_REMOTE:-upstream}"
readonly VERSION="${VERSION:-}"
readonly MODE="${1:-}"
REMOTE_MAIN=''
REMOTE_TAG=''
LOCAL_TAG=''

fail() {
    printf 'release: %s\n' "$*" >&2
    exit 1
}

require_command() {
    command -v "$1" >/dev/null 2>&1 || fail "missing command: $1"
}

require_version() {
    [[ -n "$VERSION" ]] || fail 'set VERSION (for example v1.0.0-rc.3)'
    [[ "$VERSION" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-([0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*))?$ ]] ||
        fail "invalid release version: $VERSION"
    local major="${BASH_REMATCH[1]}"
    local prerelease="${BASH_REMATCH[5]:-}"
    if [[ -n "$prerelease" ]]; then
        local identifier
        local -a identifiers
        IFS='.' read -r -a identifiers <<< "$prerelease"
        for identifier in "${identifiers[@]}"; do
            if [[ "$identifier" =~ ^[0-9]+$ && ${#identifier} -gt 1 && "$identifier" == 0* ]]; then
                fail "numeric prerelease identifiers cannot start with zero: $VERSION"
            fi
        done
    fi
    # Go modules require the /vN module-path suffix for major versions >= 2.
    [[ "$major" == 0 || "$major" == 1 ]] || fail "version $VERSION requires a /v$major module path; $MODULE has no such suffix"
}

require_repo() {
    [[ "$(git rev-parse --show-toplevel)" == "$PWD" ]] ||
        fail 'run from the Commandment repository root'
    [[ "$(sed -n 's/^module //p' go.mod)" == "$MODULE" ]] ||
        fail "go.mod does not declare $MODULE"
}

require_clean_main() {
    [[ "$(git symbolic-ref --quiet --short HEAD)" == main ]] ||
        fail 'release requires the main branch'
    [[ -z "$(git status --porcelain --untracked-files=normal)" ]] ||
        fail 'working tree must be clean, including untracked files'
    [[ "$(git rev-parse HEAD)" == "$REMOTE_MAIN" ]] ||
        fail "local main differs from $REMOTE/main; do not release stale or unpublished source"
}

require_remote() {
    local url fetch_url push_url
    fetch_url="$(git remote get-url --all "$REMOTE")" || fail "unknown Git remote: $REMOTE"
    push_url="$(git remote get-url --push --all "$REMOTE")" || fail "no push URL for remote: $REMOTE"
    [[ -n "$fetch_url" && -n "$push_url" && "$fetch_url" != *$'\n'* && "$push_url" != *$'\n'* ]] ||
        fail "remote '$REMOTE' must have exactly one fetch URL and one push URL"
    for url in "$fetch_url" "$push_url"; do
        case "$url" in
            "https://github.com/$REPOSITORY"|"https://github.com/$REPOSITORY.git"|\
            "git@github.com:$REPOSITORY"|"git@github.com:$REPOSITORY.git"|\
            "ssh://git@github.com/$REPOSITORY"|"ssh://git@github.com/$REPOSITORY.git") ;;
            *) fail "remote '$REMOTE' must fetch and push github.com/$REPOSITORY (URL: $url)" ;;
        esac
    done
    REMOTE_MAIN="$(git ls-remote --exit-code "$REMOTE" refs/heads/main)" ||
        fail "cannot read $REMOTE/main"
    REMOTE_MAIN="${REMOTE_MAIN%%[[:space:]]*}"
}

check_tag() {
    REMOTE_TAG="$(git ls-remote --tags --refs "$REMOTE" "refs/tags/$VERSION")" ||
        fail 'cannot inspect remote tag state'
    REMOTE_TAG="${REMOTE_TAG%%[[:space:]]*}"
    LOCAL_TAG=''
    if git show-ref --verify --quiet "refs/tags/$VERSION"; then
        LOCAL_TAG="$(git rev-parse "refs/tags/$VERSION")"
        [[ "$(git cat-file -t "$LOCAL_TAG")" == tag ]] || fail 'existing local tag is not annotated'
    fi
    if [[ -n "$REMOTE_TAG" ]]; then
        [[ -n "$LOCAL_TAG" && "$LOCAL_TAG" == "$REMOTE_TAG" ]] ||
            fail 'remote tag exists but does not exactly match the local annotated tag; fetch and inspect it'
    fi
    if [[ -n "$LOCAL_TAG" && -z "$REMOTE_TAG" ]]; then
        printf 'release: local tag %s already exists; publication will push it\n' "$VERSION"
    fi
}

extract_notes() {
    local output="$1" source="$2"
    awk -v version="$VERSION" '
        /^## \[/ {
            if (active) active = 0
            prefix = "## [" version "] - "
            if (index($0, prefix) == 1) {
                date = substr($0, length(prefix) + 1)
                if (date !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]$/) invalid = 1
                count++
                active = 1
                next
            }
        }
        active { print }
        END { if (count != 1 || invalid) exit 1 }
    ' "$source" > "$output" || fail "CHANGELOG.md needs exactly one dated ## [$VERSION] entry"
    grep -Eq '^[-*] [^[:space:]]' "$output" ||
        fail "CHANGELOG.md entry for $VERSION needs substantive bullet points"
}

check_readme() {
    local badge_version="${VERSION//-/--}"
    grep -Fqx "go get $MODULE@$VERSION" README.md ||
        fail "README.md installation command must select $VERSION before preparation"
    grep -Fq "<a href=\"https://github.com/$REPOSITORY/tree/$VERSION\"><img" README.md &&
        grep -Fq "Release-$badge_version-" README.md &&
        grep -Fq "alt=\"Commandment $VERSION\"" README.md ||
        fail "README.md release badge must show $VERSION before preparation"
    if [[ "$VERSION" != *-* ]]; then
        if grep -Fq 'Commandment is in prerelease development' README.md ||
           grep -Fq 'compatibility baseline has not been published yet' README.md; then
            fail 'README.md still describes an unpublished stable release'
        fi
    fi
}

check_product() {
    require_command go
    [[ "$(go env GOVERSION)" == go1.27.4 ]] ||
        fail 'Go 1.27.4 is required for release preparation'
    printf 'release: checking main-module tidiness and tooling-module integrity\n'
    GOWORK=off go mod tidy -diff
    # tools.mod is an alternate modfile with pinned tool dependencies, not a
    # separately tidyable module. Tidy here would rewrite the intentional pins.
    GOWORK=off go mod verify -modfile=tools.mod
    GOWORK=off go list -modfile=tools.mod -m all >/dev/null
    printf 'release: running lint, ordinary tests, and race tests\n'
    make lint
    make test
    make test-race
}

verify_module() {
    require_command go
    local cache
    cache="$(mktemp -d "${TMPDIR:-/tmp}/commandment-release-module.XXXXXXXX")" ||
        fail 'cannot create isolated Go module cache'
    # A fresh cache prevents a locally cached module from masking an unpublished
    # version. Force public proxy and checksum verification for the tagged module.
    if ! (trap 'rm -rf -- "$cache"' EXIT
          GOMODCACHE="$cache" GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org \
              GOPRIVATE= GONOPROXY= GONOSUMDB= GOWORK=off GOTOOLCHAIN=local \
              go mod download "$MODULE@$VERSION"); then
        fail "Go module $MODULE@$VERSION is not yet available via proxy.golang.org; retry verification without changing the tag"
    fi
    printf 'release: verified Go module %s@%s via proxy.golang.org\n' "$MODULE" "$VERSION"
}

verify_release() {
    local notes="$1"
    local body existing_prerelease expected_prerelease existing_draft existing_tag
    existing_tag="$(gh release view "$VERSION" -R "$REPOSITORY" --json tagName --jq .tagName)" ||
        fail "GitHub Release $VERSION does not exist or cannot be read"
    [[ "$existing_tag" == "$VERSION" ]] || fail 'GitHub Release tag mismatch'
    existing_prerelease="$(gh release view "$VERSION" -R "$REPOSITORY" --json isPrerelease --jq .isPrerelease)" ||
        fail 'cannot read GitHub Release classification'
    existing_draft="$(gh release view "$VERSION" -R "$REPOSITORY" --json isDraft --jq .isDraft)" ||
        fail 'cannot read GitHub Release draft state'
    expected_prerelease=false
    [[ "$VERSION" != *-* ]] || expected_prerelease=true
    [[ "$existing_prerelease" == "$expected_prerelease" && "$existing_draft" == false ]] ||
        fail 'GitHub Release classification or draft state does not match the requested release'
    body="$(gh release view "$VERSION" -R "$REPOSITORY" --json body --jq .body)" ||
        fail 'cannot read GitHub Release notes'
    [[ "$body" == "$(cat "$notes")" ]] ||
        fail 'GitHub Release notes differ from the curated CHANGELOG.md entry'
    printf 'release: verified published Git tag and GitHub Release %s\n' "$VERSION"
}

main() {
    case "$MODE" in
        prepare|publish|verify) ;;
        *) fail 'usage: VERSION=vX.Y.Z[-prerelease] scripts/release.sh {prepare|publish|verify}' ;;
    esac
    require_command git
    require_command awk
    require_version
    require_repo
    require_remote
    check_tag

    notes="$(mktemp "${TMPDIR:-/tmp}/commandment-release-notes.XXXXXXXX")"
    changelog="$(mktemp "${TMPDIR:-/tmp}/commandment-release-changelog.XXXXXXXX")"
    trap 'rm -f -- "$notes" "$changelog"' EXIT

    if [[ "$MODE" == prepare ]]; then
        require_clean_main
        [[ -z "$LOCAL_TAG" && -z "$REMOTE_TAG" ]] ||
            fail 'release tag already exists; publish the prepared tag or inspect it before retrying preparation'
        extract_notes "$notes" CHANGELOG.md
        check_readme
        check_product
        # Do not tag a different source if main changed while checks ran.
        require_remote
        require_clean_main
        check_tag
        [[ -z "$LOCAL_TAG" && -z "$REMOTE_TAG" ]] ||
            fail 'release tag appeared during preparation; inspect it before publishing'
        git tag -a "$VERSION" -m "Release $VERSION"
        printf 'release: prepared local annotated tag %s at commit %s\n' "$VERSION" "$REMOTE_MAIN"
        printf 'release: publish with: make publish-release VERSION=%s\n' "$VERSION"
        return
    fi

    require_command gh
    if [[ "$MODE" == verify ]]; then
        [[ -n "$REMOTE_TAG" ]] || fail 'the release tag is not on the remote'
        git show "refs/tags/$VERSION:CHANGELOG.md" > "$changelog" ||
            fail 'tagged commit does not contain CHANGELOG.md'
        extract_notes "$notes" "$changelog"
        verify_release "$notes"
        verify_module
        return
    fi

    require_clean_main
    [[ -n "$LOCAL_TAG" ]] ||
        fail "no prepared local tag $VERSION; run make prepare-release VERSION=$VERSION first"
    if [[ -n "$REMOTE_TAG" ]]; then
        # A tag already pushed by the prepared process is recoverable after main
        # advances; never move or recreate it.
        git merge-base --is-ancestor "refs/tags/$VERSION^{commit}" HEAD ||
            fail 'the previously published tag is not an ancestor of current main'
    else
        [[ "$(git rev-parse "refs/tags/$VERSION^{commit}")" == "$REMOTE_MAIN" ]] ||
            fail 'prepared local tag does not identify the current remote main commit'
    fi
    # Published metadata always comes from the tagged commit, not newer source.
    git show "refs/tags/$VERSION:CHANGELOG.md" > "$changelog" ||
        fail 'tagged commit does not contain CHANGELOG.md'
    extract_notes "$notes" "$changelog"
    if [[ -z "$REMOTE_TAG" ]]; then
        git push "$REMOTE" "refs/tags/$VERSION:refs/tags/$VERSION"
        check_tag
    fi

    if gh release view "$VERSION" -R "$REPOSITORY" >/dev/null 2>&1; then
        verify_release "$notes"
        return
    fi

    local -a options=(--verify-tag --title "$VERSION" --notes-file "$notes")
    if [[ "$VERSION" == *-* ]]; then
        options+=(--prerelease --latest=false)
    fi
    gh release create "$VERSION" -R "$REPOSITORY" "${options[@]}"
    verify_release "$notes"
}

main "$@"
