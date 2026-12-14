<script setup lang="ts">
import { ref, onMounted, useTemplateRef } from 'vue'
import Icon from './Icon.vue'
import type { Song } from './player'

const props = defineProps<{songs: Song[]; current?:Song; playing:boolean}>()
const emit = defineEmits<{edit:[songs:Song[]]; play:[song:Song]; close:[]}>()
const list = useTemplateRef('list')
const from = ref(-1)
const target = ref(-1)
onMounted(() => list.value?.querySelector('.playing')?.scrollIntoView({block:'center'}))
function drop(index:number) {
  if (from.value < 0) return
  const songs = [...props.songs]
  const [moved] = songs.splice(from.value,1)
  songs.splice(index,0,moved)
  emit('edit',songs)
  from.value = target.value = -1
}
</script>
<template>
  <div class="scrim" @click.self="emit('close')">
    <aside class="drawer">
      <div class="line"><h2>播放队列 · {{songs.length}}</h2><button title="关闭" @click="emit('close')"><Icon name="close"/></button></div>
      <div ref="list" class="queueList">
        <div v-if="!songs.length" class="empty">播放队列为空</div>
        <div v-for="(song,index) in songs" :key="song.file" class="queued" draggable="true"
          :class="{playing:current?.file===song.file,over:index===target}"
          @dragstart="from=index; $event.dataTransfer!.setData('text/plain',song.file)"
          @dragover.prevent="target=index" @drop.prevent="drop(index)" @dragend="target=from=-1">
          <Icon name="grip"/>
          <button class="track" @click="emit('play',song)">
            <Icon :name="current?.file===song.file && playing?'pause':'play'"/>
            <div><b>{{song.title}}</b><small>{{song.artist}}</small></div>
          </button>
          <button title="移出队列" @click="emit('edit', songs.filter(item=>item.file!==song.file))"><Icon name="close"/></button>
        </div>
      </div>
    </aside>
  </div>
</template>
