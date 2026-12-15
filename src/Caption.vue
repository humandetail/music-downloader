<script setup lang="ts">
import {ref,shallowRef} from 'vue'
import SingingText from './SingingText.vue'
import type {Paint} from './lyricPaint'
import {events,Desktop} from './mygo'
import {applyTheme} from './preferences'
import Icon from './Icon.vue'
const paint=shallowRef<Paint>()
const text=ref('声屿')
const size=ref(24)
events.line.on(line=>{
  const state=JSON.parse(line)
  text.value=state.text
  size.value=state.size
  paint.value=state.paint
  applyTheme(state.theme)
})
</script>
<template>
  <div class="caption">
    <b :style="{fontSize:size+'px'}">
      <SingingText v-if="paint" :key="text" :text="text" :paint="paint"/>
      <template v-else>{{text}}</template>
    </b>
    <button title="关闭桌面歌词" @click="Desktop.action('closeCaption')"><Icon name="close"/></button>
  </div>
</template>
<style scoped>
.caption{height:100vh;background:#211d1c;display:grid;grid-template-columns:1fr 42px;align-items:center;--app-region:drag;padding:0 12px 0 54px}
.caption b{text-align:center;color:var(--peach);font-size:clamp(16px,3.7vw,32px);line-height:1.3;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}
button{--app-region:no-drag}
</style>
