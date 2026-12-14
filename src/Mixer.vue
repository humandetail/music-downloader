<script setup lang="ts">
import {ref,watch,onMounted} from 'vue'
import {Desktop,type Device,type Song,type Effects} from './mygo'
import Icon from './Icon.vue'
const props=defineProps<{song?:Song;native:boolean;bars:number[];time:number;duration:number}>()
const emit=defineEmits<{close:[];seek:[number];error:[string]}>()
const fx=defineModel<Effects>({required:true})
const bands=['31','62','125','250','500','1k','2k','4k','8k','16k']
const presets:Record<string,number[]>={
  平直:[0,0,0,0,0,0,0,0,0,0],
  人声:[-3,-2,-1,0,2,3,4,2,0,-1],
  低音:[5,4,3,2,0,-1,-1,0,1,1],
  流行:[2,3,1,-1,0,2,2,1,2,3]
}
const devices=ref<Device[]>([])
const peaks=ref<number[]>([])
onMounted(async()=>devices.value=await Desktop.devices())
async function output(event:Event){
  const id=Number((event.target as HTMLSelectElement).value)
  try{await Desktop.output(id)}catch(e){emit('error',String(e))}
  devices.value=await Desktop.devices()
}
watch(()=>[props.song,props.native],async()=>{
  peaks.value=[]
  const file=props.song?.file
  if(!file||!props.native)return
  try{
    const wave=await Desktop.wave(file)
    if(file===props.song?.file)peaks.value=wave
  }catch{emit('error','无法读取波形')}
},{immediate:true})
</script>
<template>
  <div class="scrim modal" @click.self="emit('close')">
    <section class="picker mixer">
      <div class="line"><h2>声音</h2><button title="关闭音效" @click="emit('close')"><Icon name="close"/></button></div>
      <div v-if="native" class="scope">
        <button class="waveform" title="点击波形跳转" @click="emit('seek',$event.offsetX/($event.currentTarget as HTMLElement).clientWidth*duration)">
          <i v-for="(peak,i) in peaks" :style="{height:Math.max(3,peak*100)+'%'}" :class="{heard:i/peaks.length<time/duration}"></i>
        </button>
        <div class="spectrum"><i v-for="(_,i) in bands" :style="{height:Math.max(4,(bars[i]||0)*100)+'%'}"></i></div>
      </div>
      <small v-else-if="song">WebKit 播放仅支持倍速</small>
      <div class="line"><b>均衡器</b><div><button v-for="(values,name) in presets" @click="fx.bands=[...values]">{{name}}</button></div></div>
      <div class="bands">
        <label v-for="(label,i) in bands" :key="label">
          <span>{{fx.bands[i]}}</span>
          <input type="range" min="-12" max="12" step="1" :aria-label="label+' Hz'" v-model.number="fx.bands[i]">
          <small>{{label}}</small>
        </label>
      </div>
      <div class="line">
        <label><input type="checkbox" v-model="fx.normalize"> 自动均衡音量</label>
        <label>倍速 <select v-model.number="fx.speed"><option v-for="speed in [0.5,0.75,1,1.25,1.5,1.75,2]" :value="speed">{{speed}}×</option></select></label>
        <label>切歌 <select v-model.number="fx.fade"><option :value="0">无缝</option><option v-for="n in [1,2,3,5,8]" :value="n">淡化 {{n}} 秒</option></select></label>
      </div>
      <div class="line"><small>系统输出 · 影响所有应用</small>
        <select aria-label="系统输出" :value="devices.find(d=>d.current)?.id" @change="output">
          <option v-for="device in devices" :value="device.id">{{device.name}}</option>
        </select>
      </div>
    </section>
  </div>
</template>
<style scoped>
.mixer{width:min(600px,90vw);padding:22px 28px}
.mixer .bands + .line{margin-top:20px}
.scope{display:grid;grid-template-columns:1fr 100px;gap:28px}
.waveform,.spectrum{display:flex;height:72px;align-items:center;gap:1px;padding:0}
.spectrum{align-items:end;gap:4px}
i{flex:1;pointer-events:none;background:#72504b;border-radius:3px}
.heard,.spectrum i{background:var(--accent)}
.bands{display:flex;justify-content:space-between;background:#0002;border-radius:14px;padding:16px}
.bands label{display:grid;justify-items:center;gap:9px;color:var(--peach);font-size:12px}
.bands input{writing-mode:vertical-lr;direction:rtl;height:126px;width:20px}
input{accent-color:var(--accent)}
select{color:var(--peach);max-width:290px}
</style>
