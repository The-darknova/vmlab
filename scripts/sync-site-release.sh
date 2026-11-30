#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
REPO="${GITHUB_REPOSITORY:-The-darknova/vmlab}"
OUT_DATA="${ROOT_DIR}/site/data/release.json"
OUT_CHANGELOG="${ROOT_DIR}/site/content/docs/changelog.md"
ROOT_CHANGELOG="${ROOT_DIR}/CHANGELOG.md"

mkdir -p "$(dirname "${OUT_DATA}")" "$(dirname "${OUT_CHANGELOG}")"

RAW_RELEASES="[]"
API_URL="https://api.github.com/repos/${REPO}/releases?per_page=20"

CURL_ARGS=(-fsSL --connect-timeout 5 --max-time 10 -H "Accept: application/vnd.github+json")
if [[ -n "${GH_TOKEN:-}" ]]; then
  CURL_ARGS+=(-H "Authorization: Bearer ${GH_TOKEN}")
fi

if RESPONSE="$(curl "${CURL_ARGS[@]}" "${API_URL}" 2>/dev/null)"; then
  RAW_RELEASES="${RESPONSE}"
fi

GIT_FALLBACK="$(git -C "${ROOT_DIR}" describe --tags --abbrev=0 2>/dev/null || true)"

python3 - "${REPO}" "${RAW_RELEASES}" "${GIT_FALLBACK}" "${OUT_DATA}" <<'PY'
import json
import sys

repo, raw_json, git_fallback, out_path = sys.argv[1:5]

try:
    items = json.loads(raw_json)
    if not isinstance(items, list):
        items = []
except Exception:
    items = []

releases = []
for rel in items:
    if not isinstance(rel, dict) or rel.get("draft"):
        continue
    tag = (rel.get("tag_name") or "").strip()
    if not tag:
        continue
    published = (rel.get("published_at") or "")[:10]
    releases.append({
        "tag": tag,
        "name": (rel.get("name") or tag).strip(),
        "published_at": published,
        "url": rel.get("html_url") or f"https://github.com/{repo}/releases/tag/{tag}",
        "prerelease": bool(rel.get("prerelease", False)),
    })

if releases:
    latest = releases[0]
    payload = {
        "version": latest["tag"],
        "is_release": True,
        "published_at": latest["published_at"],
        "url": latest["url"],
        "releases": releases,
    }
else:
    version = git_fallback.strip() if git_fallback.strip() else "dev"
    payload = {
        "version": version,
        "is_release": False,
        "published_at": "",
        "url": f"https://github.com/{repo}/releases",
        "releases": [],
    }

with open(out_path, "w", encoding="utf-8") as fh:
    json.dump(payload, fh, indent=2)
    fh.write("\n")
PY

cat > "${OUT_CHANGELOG}" <<'EOF'
---
title: "Changelog"
weight: 5
---

## Published Releases

{{< github-releases >}}

---

EOF

if [[ -f "${ROOT_CHANGELOG}" ]]; then
  awk 'NR == 1 && /^# / { next } { print }' "${ROOT_CHANGELOG}" | sed '/./,$!d' >> "${OUT_CHANGELOG}"
fi
