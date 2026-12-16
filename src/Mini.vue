<script setup lang="ts">
import { ref } from 'vue'
import { Desktop, events } from './mygo'
import {applyTheme} from './preferences'
import Icon from './Icon.vue'

const pinned = ref(true)
const state = ref({ elapsed:'0:00', title:'', artist:'', cover:'', liked:false, playing:false, progress:0 })
events.miniState.on(value=>{
  const next=JSON.parse(value)
  applyTheme(next.theme)
  state.value=next
})
Desktop.action('sync')

async function pin() {
  await Desktop.pin(!pinned.value)
  pinned.value = !pinned.value
}
</script>
<template>
  <div class="compact">
    <div class="screen">
      <img v-if="state.cover" :src="state.cover" class="cover" alt="">
      <span v-else class="cover"><Icon name="note"/></span>
      <div class="compactInfo">
        <b>{{state.title || '声屿'}}</b><small>{{state.artist}}</small>
      </div>
      <time>{{state.elapsed}}</time>
      <div class="elapsed" :style="{width:state.progress+'%'}"></div>
    </div>
    <div class="controls">
      <button title="上一首" @click="Desktop.action('prev')"><Icon name="prev"/></button>
      <button id="toggle" title="播放 / 暂停" @click="Desktop.action('toggle')"><Icon :name="state.playing?'pause':'play'"/></button>
      <button title="下一首" @click="Desktop.action('next')"><Icon name="next"/></button>
      <button :class="{liked:state.liked}" title="喜欢" @click="Desktop.action('like')"><Icon :name="state.liked?'liked':'heart'"/></button>
      <button title="返回主窗口" @click="Desktop.mini(false)"><Icon name="expand"/></button>
      <button :class="{liked:pinned}" title="置顶" @click="pin"><Icon name="pin"/></button>
    </div>
  </div>
</template>
