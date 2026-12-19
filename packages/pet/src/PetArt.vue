<script setup lang="ts">
// Load only the displayed species and the poses needed by the current act.
import { computed, reactive, ref, watch } from 'vue'
import { acts, type PetAct } from './petReactions'
import { usePet, type Pet } from './usePet'
import { art, hatColors, pixelHats, hatFor, hatStyle } from './hatcheryArt'
import { PET_BLINK, PET_EGG, PET_SPRITES, petCells, type PetSpecies } from './petSprites'

const props = defineProps<{ pet?: Pet | null, species: PetSpecies | null, blink?: boolean, happy?: boolean, eggStage?: string, portrait?: boolean, act?: PetAct }>()
const { skin } = usePet()
const folder = computed(() => skin.value === 'pixel' ? null : props.eggStage ? 'egg' : props.species)
const base = computed(() => {
  if (!folder.value) return []
  if (folder.value === 'egg') return ['whole', 'crack1', 'crack2', 'open']
  return props.portrait ? ['idle'] : ['idle', 'idle_blink', 'happy']
})
const act = computed(() => props.act && folder.value && folder.value !== 'egg' ? acts[props.act] : null)
const poses = computed(() => act.value
  ? [...new Set([...base.value, ...act.value.poses.map(([, p]) => p)])]
  : base.value)
const frame = ref('')
const loaded = reactive(new Set<string>())
watch(act, (a, _, cleanup) => {
  for (const p of loaded) if (!poses.value.includes(p)) loaded.delete(p)
  frame.value = a?.poses[0][1] || ''
  if (!a) return
  const timers = a.poses.slice(1).map(([ms, p]) => setTimeout(() => { frame.value = p }, ms))
  cleanup(() => timers.forEach(clearTimeout))
}, { immediate: true })
watch(folder, () => loaded.clear())
const painted = computed(() => !!folder.value && base.value.every(p => loaded.has(p)))
const pose = computed(() => {
  if (frame.value) return loaded.has(frame.value) ? frame.value : 'idle'
  return props.eggStage || (props.happy ? 'happy' : props.blink ? 'idle_blink' : 'idle')
})
const look = computed(() => {
  const { pet, species, portrait } = props
  if (!pet?.hatchery || !species || props.eggStage || !art[species]) return
  const [, , , , , , hue, sat] = art[species]
  // The head moves in the animated pose sheets. Keep the hat on the idle head.
  const hat = painted.value && pose.value !== 'idle' && pose.value !== 'idle_blink' ? undefined : hatFor(pet.stage, pet.branch)
  return {
    hat, style: hatStyle(species, painted.value, !!portrait),
    filter: pet.shiny ? 'hue-rotate(' + hue + 'deg) saturate(' + (1 + sat) + ')' : undefined,
  }
})
const pixels = computed(() => {
  const hat = look.value?.hat
  if (!hat || painted.value) return []
  return pixelHats[hat].flatMap((row, y) => [...row].flatMap((key, x) => key === '.' ? [] : [{ x, y, c: hatColors[key] }]))
})
const cells = computed(() => {
  if (props.eggStage || !props.species) return petCells(PET_EGG)
  return petCells(PET_SPRITES[props.species], props.blink ? PET_BLINK[props.species] : undefined)
})
</script>

<template>
  <span class="np-art" :class="{ breathe: painted && !eggStage && !portrait && !act }"
    :data-act="painted && act ? props.act : undefined" :style="act ? { animationDuration: act.ms + 'ms' } : undefined" aria-hidden="true">
    <img v-for="p in poses" v-show="painted && pose === p" :style="{ filter: look?.filter }" :key="folder + '/' + p"
      :src="`./pet-painted/${folder}/${p}.webp`" alt="" draggable="false" @load="loaded.add(p)">
    <svg v-if="!painted" :style="{ filter: look?.filter }" viewBox="0 0 16 16" shape-rendering="crispEdges">
      <rect v-for="c in cells" :key="`${c.x}-${c.y}`" :x="c.x" :y="c.y" width="1" height="1" :fill="c.c" />
    </svg>
    <img v-if="look?.hat && painted" class="np-hat" :style="look.style"
      :src="'./pet-painted/hats/' + look.hat + '.webp'" alt="" draggable="false">
    <svg v-else-if="pixels.length" class="np-hat-pixel" :style="look?.style" viewBox="0 0 14 9" shape-rendering="crispEdges">
      <rect v-for="c in pixels" :key="c.y * 14 + c.x" :x="c.x" :y="c.y" width="1" height="1" :fill="c.c" />
    </svg>
  </span>
</template>
