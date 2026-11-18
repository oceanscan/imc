#!/usr/bin/env bash
# One-time setup (and key rotation) for publishing https://imc.omst.pt from
# GitHub Actions (.github/workflows/imc.yml).
#
# 1. Creates an SSH key and authorizes it on the server, restricted by rrsync to
#    writing into the site folder: it cannot open a shell or read anything.
# 2. Creates the "imc-docs" environment in the GitHub repository, usable only by
#    imc-* tags, and stores the key, the server and its host key there.
#
# Needs ssh access to the server and the GitHub CLI (gh) logged in with admin
# rights on the repository. The private key only exists in a temporary folder,
# deleted on exit. Running it again replaces the key.
set -euo pipefail

repo=${REPO:-oceanscan/imc}
host=${DOCS_HOST:-72.62.44.120}
user=${DOCS_USER:-omst}
site=${DOCS_DIR:-/home/omst/imc-docs/site}
env=imc-docs
comment="imc-docs-ci@github.com/$repo"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "* Checking the server's host key"
ssh-keyscan -t ed25519 "$host" 2>/dev/null > "$tmp/known_hosts"
scanned=$(awk '{print $3}' "$tmp/known_hosts")
trusted=$(ssh-keygen -F "$host" 2>/dev/null | awk '!/^#/ && $2 == "ssh-ed25519" {print $3}')
if [ -z "$scanned" ] || [ "$scanned" != "$trusted" ]; then
  echo "The ed25519 host key of $host is not the one in ~/.ssh/known_hosts; stopping." >&2
  exit 1
fi

echo "* Creating the deploy key"
ssh-keygen -q -t ed25519 -N '' -C "$comment" -f "$tmp/key"

echo "* Authorizing it on $user@$host for $site only (rrsync, write-only)"
line="command=\"/usr/bin/rrsync -wo $site\",restrict $(cat "$tmp/key.pub")"
# Replaces a previous key of this repository, keeps every other key, and refuses
# to write a file that would lose any of them.
# Unquoted on purpose: $site, $comment and $line expand here, \$ ones on the server.
# shellcheck disable=SC2087
ssh "$user@$host" sh -s <<EOF
set -eu
f=\$HOME/.ssh/authorized_keys
test -d "$site"
cp "\$f" "\$f.bak-imc-docs"
others=\$(grep -cvF " $comment" "\$f" || true)
{ grep -vF " $comment" "\$f" || true; printf '%s\n' '$line'; } > "\$f.new"
test "\$(wc -l < "\$f.new")" -eq \$((others + 1))
chmod 600 "\$f.new" && mv "\$f.new" "\$f"
EOF

echo "* Testing it with a dry run"
rsync -n -a -e "ssh -i $tmp/key -o IdentitiesOnly=yes -o BatchMode=yes -o UserKnownHostsFile=$tmp/known_hosts" \
  "$tmp/known_hosts" "$user@$host:./.deploy-test" > /dev/null
if ssh -i "$tmp/key" -o IdentitiesOnly=yes -o BatchMode=yes -o UserKnownHostsFile="$tmp/known_hosts" \
  "$user@$host" true 2>/dev/null; then
  echo "The key can open a shell on the server; stopping." >&2
  exit 1
fi

echo "* Creating the $env environment in $repo, for imc-* tags only"
gh api -X PUT "repos/$repo/environments/$env" --silent \
  -F 'deployment_branch_policy[protected_branches]=false' \
  -F 'deployment_branch_policy[custom_branch_policies]=true'
if ! gh api "repos/$repo/environments/$env/deployment-branch-policies" --jq '.branch_policies[].name' | grep -qx 'imc-\*'; then
  gh api -X POST "repos/$repo/environments/$env/deployment-branch-policies" --silent -f name='imc-*' -f type=tag
fi

echo "* Storing the key and the server in the $env environment"
gh secret set DOCS_SSH_KEY --env "$env" -R "$repo" < "$tmp/key"
gh variable set DOCS_HOST --env "$env" -R "$repo" --body "$host"
gh variable set DOCS_USER --env "$env" -R "$repo" --body "$user"
gh variable set DOCS_KNOWN_HOSTS --env "$env" -R "$repo" < "$tmp/known_hosts"

echo "Done. The previous authorized_keys is in ~/.ssh/authorized_keys.bak-imc-docs on $host."
