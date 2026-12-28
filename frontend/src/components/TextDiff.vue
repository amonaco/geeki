<script setup>
import { computed, ref, watch } from 'vue'
import { diffText } from '../diff'

const props = defineProps({ before: { type: String, required: true }, after: { type: String, required: true } })
const blocks = computed(() => diffText(props.before, props.after))
const opened = ref(new Set())
watch(blocks, () => { opened.value = new Set() })

const SIGNS = { add: '+', del: '−' }
</script>

<template>
  <div v-if="blocks.length" class="diff">
    <template v-for="(block, i) in blocks" :key="i">
      <button v-if="block.type === 'gap' && !opened.has(i)" type="button" class="gap" @click="opened.add(i)">
        Show {{ block.lines.length }} unchanged lines
      </button>
      <template v-else>
        <div v-for="(line, n) in block.lines" :key="n" class="diff-line" :class="block.type">
          <span>{{ SIGNS[block.type] }}</span>
          <span><component :is="part.changed ? (block.type === 'add' ? 'ins' : 'del') : 'span'" v-for="(part, k) in line" :key="k">{{ part.text }}</component></span>
        </div>
      </template>
    </template>
  </div>
</template>
