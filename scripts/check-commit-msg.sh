#!/bin/sh
set -eu

msg_file="${1:?usage: check-commit-msg.sh <commit-msg-file>}"

# Read subject (first non-empty, non-comment line) and verify blank line before body.
subject=""
second_line=""
saw_subject=0
while IFS= read -r line || [ -n "$line" ]; do
	case "$line" in
		\#*) continue ;;
	esac
	if [ "$saw_subject" -eq 0 ]; then
		if [ -z "$line" ]; then
			continue
		fi
		subject="$line"
		saw_subject=1
	else
		second_line="$line"
		break
	fi
done <"$msg_file"

fail() {
	printf 'commit-msg: %s\n' "$1" >&2
	exit 1
}

if [ -z "$subject" ]; then
	fail "commit message must not be empty"
fi

# Allow git-generated commits.
case "$subject" in
	Merge\ * | Revert\ \"*\" | fixup!\ * | squash!\ * | amend!\ *)
		exit 0
		;;
esac

if printf '%s\n' "$subject" | grep -Eiq '^(feat|fix|chore|docs|style|refactor|perf|test|build|ci|revert)(\([^)]+\))?!?:[[:space:]]'; then
	fail "conventional commit prefixes are not allowed (e.g. feat:, fix:, chore:)"
fi

case "$subject" in
	[a-z]*) ;;
	*)
		fail "subject must start with a lowercase letter"
		;;
esac

case "$subject" in
	*.)
		fail "subject must not end with a period"
		;;
esac

max_len=75
subject_len=$(printf '%s' "$subject" | wc -m | tr -d ' ')
if [ "$subject_len" -gt "$max_len" ]; then
	fail "subject must be at most $max_len characters (got $subject_len)"
fi

if [ -n "$second_line" ]; then
	fail "leave a blank line between the subject and body"
fi
