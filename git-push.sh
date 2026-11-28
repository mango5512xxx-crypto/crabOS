#!/usr/bin/env bash
# Push crabOS to GitHub using whatever credentials are already configured.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT_DIR"

HTTPS_URL="https://github.com/mango5512xxx-crypto/crabOS.git"
SSH_URL="git@github.com:mango5512xxx-crypto/crabOS.git"

# Use SSH if a key exists, otherwise HTTPS (credential helper / token / gh).
if compgen -G "$HOME/.ssh/id_*" >/dev/null 2>&1; then
    REPO_URL="${CRAB_GIT_REPO:-$SSH_URL}"
else
    REPO_URL="${CRAB_GIT_REPO:-$HTTPS_URL}"
fi

if [ ! -d .git ]; then
    git init -b main
fi
git branch -M main

# Local identity only; no secrets are stored in the repo.
if ! git config user.name >/dev/null 2>&1; then
    git config user.name "${GIT_NAME:-mango5512xxx-crypto}"
fi
if ! git config user.email >/dev/null 2>&1; then
    git config user.email "${GIT_EMAIL:-mango5512xxx-crypto@users.noreply.github.com}"
fi

if [ ! -f .gitignore ]; then
    cat > .gitignore <<'EOF'
work/
out/
test-disk.img
crabos.iso
crab-install/target/
overlay/bin/crab-install
*.tar.xz
*.tar.gz
*.tar.bz2
index.html
EOF
fi

if git remote get-url origin >/dev/null 2>&1; then
    git remote set-url origin "$REPO_URL"
else
    git remote add origin "$REPO_URL"
fi

git add -A
if git diff --cached --quiet; then
    echo "Nothing new to commit."
else
    git commit -m "crabOS update $(date '+%Y-%m-%d %H:%M')"
fi

# Pull only if the remote is reachable and has history.
if git ls-remote --exit-code origin HEAD >/dev/null 2>&1; then
    git pull --rebase origin main || git pull origin main --allow-unrelated-histories --no-edit
else
    echo "Remote is empty or unreachable; skipping pull."
fi

git push -u origin main
echo "Pushed to $REPO_URL"
