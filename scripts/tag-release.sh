#!/bin/sh
# Creates the annotated tag vVERSION on HEAD, listing the commits since the
# last v* tag, and pushes it. The tagger comes from GIT_COMMITTER_NAME and
# GIT_COMMITTER_EMAIL.
#
# Usage: scripts/tag-release.sh VERSION
set -eu

tag=v$1
last=$(git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || true)
{
	echo "Release $tag"
	echo
	git log --format='- %s' ${last:+"$last..HEAD"}
} | git tag -a -F - "$tag"
git push origin "$tag"
