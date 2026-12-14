<script setup lang="ts">
import { onMounted, onUnmounted, useTemplateRef } from 'vue'
import {themes,type Theme} from './preferences'
const props=defineProps<{theme:Theme}>()
const surface = useTemplateRef<HTMLCanvasElement>('surface')
let observer: ResizeObserver
onMounted(() => {
 const canvas = surface.value!
observer = new ResizeObserver(()=>{
 const width=canvas.clientWidth
 const height=canvas.clientHeight
 if(!width)return
 canvas.width=width*2
 canvas.height=height*2
 const ctx=canvas.getContext('2d')!
 ctx.scale(2,2)
 const scale=Math.min(width/1050,height/230)
 ctx.translate(width*(width < 650 ? .78 : .70),height*.54)
 ctx.scale(scale,scale)
 const circle=Math.PI*2
 function disc(radius: number, color: string){
  ctx.fillStyle=color
  ctx.beginPath()
  ctx.arc(0,0,radius,0,circle)
  ctx.fill()
 }
 const vinyl = themes[props.theme].discs
 const grooves = ['#ffffff24', '#20141438', '#20141438']
 for(let layer=2;layer>=0;layer--){
  ctx.save()
  ctx.translate((layer-1)*111,-(layer-1)*16)
  ctx.rotate(-.38)
  ctx.scale(.86,1)
  disc(172,'#261919')
  disc(170,vinyl[layer])
  ctx.strokeStyle=grooves[layer]
  ctx.lineWidth=1
  for(let radius=64;radius<168;radius+=4){
   if(radius===92 || radius===128)continue
   ctx.beginPath()
   ctx.arc(0,0,radius,0,circle)
   ctx.stroke()
  }
  disc(60,'#171415')
  disc(53,themes[props.theme].accent)
  disc(6,'#211d1e')
  ctx.fillStyle='#211d1e'
  ;[9,16,25,13,19,11,6].forEach((h,i)=>ctx.fillRect(i*5-16,-28-h/2,3,h))
  ctx.fillRect(-17,25,34,2)
  ctx.fillRect(-10,30,20,1)
  ctx.restore()
 }
 for(const [x,y,r] of [[-337,-69,14],[-305,-86,5],[293,54,17],[322,24,6],[-252,78,8]]){
  ctx.save()
  ctx.translate(x,y)
  ctx.scale(r,r)
  ctx.fillStyle='#fff6dd'
  ctx.beginPath()
  ctx.moveTo(0,-1)
  for(let i=0;i<4;i++){
   ctx.quadraticCurveTo(.04,-.04,1,0)
   ctx.rotate(Math.PI/2)
  }
  ctx.fill()
  ctx.restore()
 }
})
observer.observe(canvas)
})
onUnmounted(() => observer.disconnect())
</script>
<template><canvas ref="surface" aria-hidden="true"></canvas></template>
