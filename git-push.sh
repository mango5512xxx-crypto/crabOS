#!/usr/bin/env bash
# Push crabOS to GitHub using whatever credentials are already configured.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT_DIR"

HTTPS_URL="https://github.com/mango5512xxx-crypto/crabOS.git"
SSH_URL="git@github.com:mango5512xxx-crypto/crabOS.git"

# Use SSH if a private key exists, otherwise HTTPS (credential helper / token / gh).
USE_SSH=0
for k in "$HOME"/.ssh/id_*; do
    case "$k" in *.pub) continue ;; esac
    [ -f "$k" ] && USE_SSH=1 && break
done
if [ "$USE_SSH" = "1" ]; then
    REPO_URL="${CRAB_GIT_REPO:-$SSH_URL}"
else
    REPO_URL="${CRAB_GIT_REPO:-$HTTPS_URL}"
fi

if [ ! -d .git ]; then
    git init -q
fi
# "git branch -M" fails on an unborn branch, so handle that case separately.
if git rev-parse --verify -q HEAD >/dev/null; then
    git branch -M main
else
    git symbolic-ref HEAD refs/heads/main
fi

# Local identity only; no secrets are stored in the repo.
if ! git config user.name >/dev/null 2>&1; then
    git config user.name "${GIT_NAME:-mango5512xxx-crypto}"
fi
if ! git config user.email >/dev/null 2>&1; then
    git config user.email "${GIT_EMAIL:-mango5512xxx-crypto@users.noreply.github.com}"
fi

# build.sh unpacks the kernel/musl/busybox sources into the repo root;
# without these entries "git add -A" would commit the whole Linux tree.
touch .gitignore
for pat in work/ out/ test-disk.img crabos.iso crab-install/target/ overlay/bin/crab-install \
           linux-*/ musl-*/ busybox-*/ musl-out/ rootfs/ \
           '*.tar.xz' '*.tar.gz' '*.tar.bz2' '*.part' index.html; do
    grep -qxF -- "$pat" .gitignore || echo "$pat" >> .gitignore
done

if git remote get-url origin >/dev/null 2>&1; then
    git remote set-url origin "$REPO_URL"
else
    git remote add origin "$REPO_URL"
fi

git add -A
if git diff --cached --quiet; then
    echo "Nothing new to commit."
else
    git commit -q -m "crabOS update $(date '+%Y-%m-%d %H:%M')"
fi

# Pull only if the remote has a main branch.
if git ls-remote --exit-code --heads origin main >/dev/null 2>&1; then
    if ! git pull --rebase origin main; then
        git rebase --abort 2>/dev/null || true   # don't leave the repo mid-rebase
        git pull --no-rebase --allow-unrelated-histories --no-edit origin main
    fi
else
    echo "Remote has no main branch (or is unreachable); skipping pull."
fi

git push -u origin main
echo "Pushed to $REPO_URL"
