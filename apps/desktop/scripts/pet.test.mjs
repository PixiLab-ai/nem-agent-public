import { strict as assert } from 'node:assert'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { acts, reactionPicker } from '../../../packages/pet/src/petReactions.ts'
import { PET_SPRITES } from '../../../packages/pet/src/petSprites.ts'

test('speech and idle share a cooldown and a tap still gets one response', () => {
  const pick = reactionPicker()
  const first = pick('speech', 0)
  assert.ok(first)
  for (let ms = 100; ms < 90_000; ms += 1000) {
    assert.equal(pick('speech', ms), undefined)
    assert.equal(pick('idle', ms), undefined)
  }
  const second = pick('idle', 90_000)
  assert.ok(second && second !== first)
  const tap = pick('tap', 91_000)
  assert.ok(tap && tap !== second)
  assert.equal(pick('speech', 91_100), undefined)
  assert.ok(pick('speech', 181_000))
})

test('every desktop species has the local poses for every reaction', () => {
  const poses = new Set(['idle', 'idle_blink', 'happy'])
  for (const act of Object.values(acts)) {
    assert.equal(act.poses[0][0], 0)
    let prev = -1
    for (const [ms, pose] of act.poses) {
      assert.ok(ms > prev && ms < act.ms)
      prev = ms
      poses.add(pose)
    }
  }
  for (const species of Object.keys(PET_SPRITES)) {
    for (const pose of poses) {
      const file = new URL(`../src/overlay/public/pet-painted/${species}/${pose}.webp`, import.meta.url)
      assert.equal(readFileSync(file).toString('ascii', 8, 12), 'WEBP', file.pathname)
    }
  }
})
