// Maintainer command. Builds use the checked-in copies and need no Swarm checkout.
import { copyFileSync, mkdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'

const source = resolve(import.meta.dirname, '../../../../swarm/public/pet-painted')
const dest = resolve(import.meta.dirname, '../src/overlay/public/pet-painted')
const { pets, egg_poses } = JSON.parse(readFileSync(resolve(source, 'manifest.json'), 'utf8'))
function copy(species, poses) {
  mkdirSync(resolve(dest, species), { recursive: true })
  for (const pose of poses) {
    const file = species + '/' + pose + '.webp'
    copyFileSync(resolve(source, file), resolve(dest, file))
  }
}
for (const species of Object.keys(pets)) copy(species, ['idle', 'idle_blink', 'happy'])
copy('egg', egg_poses)
