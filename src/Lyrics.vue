<script setup lang="ts">
import { ref, watch, useTemplateRef } from 'vue'
import type { Song } from './player'
import Icon from './Icon.vue'
import SingingText from './SingingText.vue'
import type {LyricLine, Paint} from './lyricPaint'

const props = defineProps<{song:Song; base:string; time:number;lines:LyricLine[];paint?:Paint;active:number; liked:boolean}>()
defineEmits<{close:[]; seek:[seconds:number]; like:[]}>()
const offset=defineModel<number>('offset',{required:true})
const panel = useTemplateRef('panel')
const tone = ref('#30211e')
watch(()=>props.active, index => {
  const element = panel.value?.children[Math.max(0,index)]
  element?.scrollIntoView({behavior:'smooth',block:'center'})
},{flush:'post',immediate:true})

function tint(event: Event) {
  const canvas = document.createElement('canvas')
  canvas.width = canvas.height = 1
  const ctx = canvas.getContext('2d')!
  ctx.drawImage(event.target as HTMLImageElement,0,0,1,1)
  const [r,g,b] = ctx.getImageData(0,0,1,1).data
  tone.value = 'rgb('+Math.round(39+r*.14)+','+Math.round(24+g*.09)+','+Math.round(22+b*.08)+')'
}
</script>
<template>
  <section class="lyrics" :style="{backgroundColor:tone}">
    <button class="back" title="收起歌词" @click="$emit('close')"><Icon name="close"/></button>
    <div class="sleeve">
      <img v-if="song.cover" crossorigin="anonymous" :src="base+'/covers?name='+encodeURIComponent(song.cover)" alt="" @load="tint">
      <div v-else class="emptyCover"><Icon name="note"/></div>
      <div class="line">
        <div><h2>{{song.title}}</h2><span>{{song.artist}}</span></div>
        <button :class="{liked}" title="喜欢" @click="$emit('like')"><Icon :name="liked?'liked':'heart'"/></button>
      </div>
      <div class="timing">
        <template v-if="lines.some(line=>line[1]!==null)">
          <button @click="offset-=100">提前</button>
          <button title="重置歌词时间" @click="offset=0">{{(offset/1000).toFixed(1)}} 秒</button>
          <button @click="offset+=100">延后</button>
        </template>
        <slot/>
      </div>
    </div>
    <p v-if="!lines.length" class="empty">暂无本地歌词</p>
    <div v-else ref="panel" class="verses">
      <button v-for="([text,stamp],index) in lines" :key="index" :class="{singing:active===index}"
        :disabled="stamp===null" @click="stamp!==null && $emit('seek',Math.max(0,stamp/1000))">
        <SingingText v-if="active===index && paint" :text="text" :paint="paint"/>
        <template v-else>{{text}}</template>
      </button>
    </div>
  </section>
</template>
