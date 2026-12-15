// Comparing two versions of the app (0.1.0-alpha.7, 0.1.0, 1.2.3-beta.2): which is newer. Pure.
// Used for one rule: a running nemd of a NEWER version is never replaced by this app's older one
// (a second, older copy of the app started beside a newer one — 2026-12-11).

function parts(v: string): { core: number[], pre: string[] } | null {
  const m = /^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+.*)?$/.exec(v.trim())
  if (!m) return null
  return { core: [Number(m[1]), Number(m[2]), Number(m[3])], pre: m[4] ? m[4].split('.') : [] }
}

/** semver order: -1, 0, 1; null when either one isn't a version (a development build's "dev"). */
export function compareVersions(a: string, b: string): number | null {
  const x = parts(a)
  const y = parts(b)
  if (!x || !y) return null
  for (let i = 0; i < 3; i++) if (x.core[i] !== y.core[i]) return x.core[i] < y.core[i] ? -1 : 1
  // a release is newer than its own pre-releases
  if (!x.pre.length || !y.pre.length) return x.pre.length === y.pre.length ? 0 : x.pre.length ? -1 : 1
  for (let i = 0; i < Math.max(x.pre.length, y.pre.length); i++) {
    const p = x.pre[i]
    const q = y.pre[i]
    if (p === undefined) return -1
    if (q === undefined) return 1
    if (p === q) continue
    const pn = /^\d+$/.test(p)
    const qn = /^\d+$/.test(q)
    if (pn && qn) return Number(p) < Number(q) ? -1 : 1
    if (pn !== qn) return pn ? -1 : 1 // a number sorts before a word
    return p < q ? -1 : 1
  }
  return 0
}

/** `theirs` is strictly newer than `ours`; false when it can't be told. */
export function isNewer(theirs: string, ours: string): boolean {
  return compareVersions(theirs, ours) === 1
}
