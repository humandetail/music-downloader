<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'

const props = defineProps<{ volume:number; muted:boolean }>()
const emit = defineEmits<{ change:[level:number] }>()
const percent = computed(() => Math.round(props.volume * 100))
const slider = useTemplateRef<HTMLInputElement>('slider')
let origin = 0
let start = 0

function set(value:number) {
  const next = Math.max(0, Math.min(100, Math.round(value)))
  if (next !== percent.value || props.muted) emit('change', next / 100)
}
function grab(event:PointerEvent) {
  if (!event.isPrimary || event.button !== 0) return
  const dial = event.currentTarget as HTMLElement
  slider.value!.focus({preventScroll:true})
  dial.setPointerCapture(event.pointerId)
  origin = event.clientX - event.clientY
  start = percent.value
}
function turn(event:PointerEvent) {
  if ((event.currentTarget as HTMLElement).hasPointerCapture(event.pointerId))
    set(start + (event.clientX - event.clientY - origin) / 1.6)
}
</script>

<template>
  <div class="dial" :class="{silent:muted}" :style="{'--angle': (percent * 2.7 - 135)+'deg'}"
    @pointerdown.prevent="grab" @pointermove="turn" @wheel.prevent="set(percent - Math.sign($event.deltaY)*2)"
    :title="'音量 '+percent+'% · 拖动或滚动调节'">
    <div class="wheel"></div>
    <input ref="slider" type="range" min="0" max="100" :value="percent" aria-label="音量"
      :aria-valuetext="muted?'静音':percent+'%'"
      @input="set(($event.target as HTMLInputElement).valueAsNumber)">
    <span aria-hidden="true">{{muted?'静音':percent+'%'}}</span>
  </div>
</template>

<style scoped>
.dial{position:relative;width:88px;height:88px;flex:none;display:grid;place-items:center;user-select:none;touch-action:none;cursor:grab}
.dial::before,.dial::after,.wheel::before,.wheel::after{content:'';position:absolute;border-radius:50%}
.dial::before{
  inset:0;background:repeating-conic-gradient(from -136deg,#cad0d8 0deg 1.6deg,transparent 1.6deg 9deg);
  mask:radial-gradient(closest-side,transparent 87%,black 88%) intersect,conic-gradient(from -137deg,black 274deg,transparent 274deg)
}
.dial::after{
  inset:5px;background:conic-gradient(from -135deg,var(--accent) calc(135deg + var(--angle)),transparent 0);
  mask:radial-gradient(closest-side,transparent 95%,black 96%)
}
.wheel{
  position:relative;width:64px;height:64px;border-radius:50%;
  background:conic-gradient(#e8eaeb,#85888b,#33383c,#a4a6a8,#494b50,#d8dbdf,#696c72,#e8eaeb);
  box-shadow:0 0 0 3px #0b0e12,0 2px 0 3px #50555d,0 6px 8px 3px #000a
}
.wheel::before{
  inset:3px;box-shadow:inset 0 1px 2px #fff6,0 1px 2px #000;
  background:repeating-radial-gradient(circle,#fff2 0,transparent .6px,#0003 1px,transparent 1.6px),
    conic-gradient(from -25deg,#51565a,#adb2b6 11%,#42464a 26%,#73797d 39%,#40454b 50%,#a2a6a9 62%,#383d42 77%,#878b90 90%,#51565a)
}
.wheel::after{
  width:3px;height:12px;top:4px;left:calc(50% - 1.5px);transform-origin:50% 28px;transform:rotate(var(--angle));
  border-radius:2px;background:var(--accent);box-shadow:0 0 0 1px #151617,0 0 5px var(--accent)
}
.silent::after{opacity:0}
.silent .wheel::after{background:#222;box-shadow:none}
.dial input[type=range]{position:absolute;inset:0;margin:0;width:100%;height:100%;opacity:0;pointer-events:none}
.dial:active{cursor:grabbing}
.dial:has(:focus-visible) .wheel{outline:2px solid var(--accent);outline-offset:4px}
span{position:absolute;bottom:-5px;font:11px/1 Menlo,monospace;color:var(--ink);text-shadow:0 1px 2px black}
</style>
