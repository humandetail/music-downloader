<script setup lang="ts">
import {computed,watch,ref} from 'vue'
import {cursor,letters,mediaTime,type Paint} from './lyricPaint'

const props=defineProps<{text:string;paint:Paint}>()
const chars=computed(()=>letters(props.text))
const root=ref<HTMLElement>()
watch([root,()=>props.paint],([el,paint],_,cleanup)=>{
  if(!el)return
  let frame=0
  function draw(){
    const at=mediaTime(paint)
    const pos=cursor(paint.marks,at)
    el!.style.setProperty('--pos',String(pos))
    if(paint.colors.length>1)el!.style.setProperty('--phase',String(at/800))
    if(paint.rate && pos<paint.marks.length-1)frame=requestAnimationFrame(draw)
  }
  draw()
  cleanup(()=>cancelAnimationFrame(frame))
},{flush:'post'})
</script>
<template>
  <span ref="root" class="paint" :class="{flow:paint.colors.length>1}"
    :style="{'--first':paint.colors[0],'--last':paint.colors[1]}">
    <span v-for="(char,i) in chars" :key="i" :style="{'--i':i}">{{char}}</span>
  </span>
</template>
<style scoped>
.paint{animation:appear .16s ease-out}
.paint>span{
  --edge:clamp(0%,calc((var(--pos,0) - var(--i))*100%),100%);
  --fill:var(--first);
  background:linear-gradient(90deg,var(--fill) var(--edge),#eee6e2 var(--edge));
  background-clip:text;-webkit-background-clip:text;color:transparent
}
.flow>span{--fill:color-mix(in srgb,var(--first) calc(50% + 50% * sin(var(--phase,0) - var(--i)*.48)),var(--last))}
@keyframes appear{from{opacity:.55}to{opacity:1}}
</style>
