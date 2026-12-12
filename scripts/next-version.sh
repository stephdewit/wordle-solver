#!/bin/sh
# Works out the next release from the commits since the last v* tag.
#
# Usage: scripts/next-version.sh PATH...
#
# PATHs are what goes into the image: nothing to release unless one of them
# changed since the last tag. The bump follows Conventional Commits: a breaking
# change is major (minor while at 0.x), feat is minor, anything else is patch.
#
# Writes release=true|false and version=X.Y.Z (no leading v) to $GITHUB_OUTPUT,
# or to stdout when it is unset.
set -eu

out=${GITHUB_OUTPUT:-/dev/stdout}
last=$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' 2>/dev/null || true)

if [ -n "$last" ]; then
	if git diff --quiet "$last" HEAD -- "$@"; then
		echo "Nothing to release: no change to $* since $last" >&2
		echo "release=false" >>"$out"
		exit 0
	fi
	range="$last..HEAD"
	current=${last#v}
else
	range=HEAD
	current=0.0.0
fi

major=${current%%.*}
rest=${current#*.}
minor=${rest%%.*}
patch=${rest#*.}
patch=${patch%%[!0-9]*}

log=$(git log --format='%s%n%b' "$range")
if printf '%s\n' "$log" | grep -qE '^[a-z]+(\([^)]*\))?!:|^BREAKING[ -]CHANGE:'; then
	bump=major
elif printf '%s\n' "$log" | grep -qE '^feat(\([^)]*\))?:'; then
	bump=minor
else
	bump=patch
fi
if [ "$bump" = major ] && [ "$major" -eq 0 ]; then
	bump=minor
fi

case $bump in
major) major=$((major + 1)) minor=0 patch=0 ;;
minor) minor=$((minor + 1)) patch=0 ;;
patch) patch=$((patch + 1)) ;;
esac

version=$major.$minor.$patch
echo "Releasing $version ($bump bump since ${last:-the first commit})" >&2
echo "release=true" >>"$out"
echo "version=$version" >>"$out"
