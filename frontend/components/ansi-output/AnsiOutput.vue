<script setup lang="ts">
import { computed } from 'vue'
import { parseAnsi, type AnsiStyle } from '@/lib/ansi'

const props = defineProps<{ text: string }>()

const segments = computed(() => parseAnsi(props.text))

function styleOf(style: AnsiStyle) {
  return {
    color: style.color,
    backgroundColor: style.background,
    fontWeight: style.bold ? 'bold' : undefined,
    opacity: style.dim ? 0.7 : undefined,
    fontStyle: style.italic ? 'italic' : undefined,
    textDecoration: style.underline ? 'underline' : undefined,
  }
}
</script>

<template>
  <span
    v-for="(segment, index) in segments"
    :key="index"
    :style="styleOf(segment.style)"
    >{{ segment.text }}</span
  >
</template>
