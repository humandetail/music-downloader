<script setup lang="ts">
import {ref,watch,onMounted} from 'vue'
import {Desktop,type Device,type Song,type Effects} from './mygo'
import Icon from './Icon.vue'
const props=defineProps<{outputMode:string;song?:Song;native:boolean;backing:boolean;separation?:{title:string;progress:number};switching:boolean;bars:number[];time:number;duration:number}>()
const emit=defineEmits<{outputMode:[mode:string];close:[];karaoke:[];seek:[number];error:[string]}>()
const fx=defineModel<Effects>({required:true})
const bands=['31','62','125','250','500','1k','2k','4k','8k','16k']
const widePreset='3D 丽音'
const presets:Record<string,number[]>={
  平直:[0,0,0,0,0,0,0,0,0,0],
  人声:[-7,-6,-4,-2,0,2,4,2,-2,-4],
  低音:[3,5,3,0,-3,-4,-4,-3,-3,-4],
  流行:[-3,0,2,3,1,-1,1,2,0,-2],
  [widePreset]:[2,3,0,-4,-3,-1,1,3,5,4],
  摇滚:[2,2,-2,-5,-3,1,4,4,1,0],
  爵士:[-3,1,3,1,-2,-3,-1,0,3,2],
  古典:[0,0,0,0,0,0,-1,-3,-5,-6],
  电子:[5,3,-1,-4,-5,-3,-1,1,4,3],
  清晨轻听:[-5,-3,0,2,2,0,-3,-5,-6,-6]
}
function applyPreset(name:string){
  fx.value={...fx.value,bands:[...presets[name]],widen:name===widePreset}
}
function isActive(name:string){
  return fx.value.widen===(name===widePreset)&&presets[name].every((v,i)=>v===fx.value.bands[i])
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
      <div class="line">
        <b>均衡器</b>
        <button v-if="native || separation" :disabled="switching" :class="{active:backing}" @click="emit('karaoke')">
          {{separation?'取消生成':backing?'切回原唱':'K 歌 · 切换伴奏'}}
        </button>
      </div>
      <div v-if="separation" class="line" role="status">
        <small>正在生成《{{separation.title}}》伴奏</small>
        <span>{{separation.progress}}%</span>
      </div>
      <div class="presets">
        <button v-for="name in Object.keys(presets)" :key="name" :aria-pressed="isActive(name)"
          :class="{active:isActive(name)}" @click="applyPreset(name)">{{name}}</button>
      </div>
      <div class="bands">
        <label v-for="(label,i) in bands" :key="label">
          <span>{{fx.bands[i]}}</span>
          <input type="range" min="-12" max="12" step="1" :aria-label="label+' Hz'" v-model.number="fx.bands[i]">
          <small>{{label}}</small>
        </label>
      </div>
      <div class="line">
        <label><input type="checkbox" v-model="fx.normalize"> 自动均衡音量</label>
        <label>倍速 <select :disabled="!!outputMode" v-model.number="fx.speed"><option v-for="speed in [0.5,0.75,1,1.25,1.5,1.75,2]" :value="speed">{{speed}}×</option></select></label>
        <label>切歌 <select v-model.number="fx.fade"><option :value="0">无缝</option><option v-for="n in [1,2,3,5,8]" :value="n">淡化 {{n}} 秒</option></select></label>
      </div>
      <label class="line">原生播放输出
        <select :value="outputMode" @change="emit('outputMode',($event.target as HTMLSelectElement).value)">
          <option value="">共享混音</option>
          <option value="source">原采样率</option>
          <option value="exclusive">独占 · 原采样率</option>
        </select>
      </label>
      <small>原采样率仅支持 1×，可能更改设备采样率。独占会影响其他应用发声。</small>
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
.presets{display:grid;grid-template-columns:repeat(auto-fit,minmax(86px,1fr));gap:4px;margin-bottom:12px}
.presets button{padding:7px 4px}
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
