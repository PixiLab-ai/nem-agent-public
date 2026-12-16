<script setup lang="ts">
// The same three poses as the site's corner pet. Keep the pixel sprite until
// the whole set is available, so a missing pose never makes the pet disappear.
import { computed, ref, watch } from 'vue'
import { usePet } from './usePet'
import { PET_BLINK, PET_EGG, PET_SPRITES, petCells, type PetSpecies } from './petSprites'

const props = defineProps<{ species: PetSpecies | null, blink?: boolean, happy?: boolean, eggStage?: string, portrait?: boolean }>()
const { skin } = usePet()
const folder = computed(() => skin.value === 'pixel' ? null : props.eggStage ? 'egg' : props.species)
const poses = computed(() => {
  if (!folder.value) return []
  if (folder.value === 'egg') return ['whole', 'crack1', 'crack2', 'open']
  return props.portrait ? ['idle'] : ['idle', 'idle_blink', 'happy']
})
const pose = computed(() => props.eggStage || (props.happy ? 'happy' : props.blink ? 'idle_blink' : 'idle'))
const loaded = ref(0)
watch(folder, () => { loaded.value = 0 })
const painted = computed(() => !!folder.value && loaded.value === poses.value.length)
const cells = computed(() => {
  if (props.eggStage || !props.species) return petCells(PET_EGG)
  return petCells(PET_SPRITES[props.species], props.blink ? PET_BLINK[props.species] : undefined)
})
</script>

<template>
  <span class="np-art" :class="{ breathe: painted && !eggStage && !portrait }" aria-hidden="true">
    <img v-for="p in poses" v-show="painted && pose === p" :key="folder + '/' + p"
      :src="`./pet-painted/${folder}/${p}.webp`" alt="" draggable="false" @load="loaded++">
    <svg v-if="!painted" viewBox="0 0 16 16" shape-rendering="crispEdges">
      <rect v-for="c in cells" :key="`${c.x}-${c.y}`" :x="c.x" :y="c.y" width="1" height="1" :fill="c.c" />
    </svg>
  </span>
</template>
