<script setup lang="ts">
import {ref,onMounted} from 'vue'
import {Desktop} from './mygo'
import {themes,type Theme} from './preferences'
import Icon from './Icon.vue'
import {paintModes,type PaintMode} from './lyricPaint'
const keys=ref<string[]>([])
const message=ref('')
onMounted(async()=>keys.value=await Desktop.shortcuts())
async function saveKeys(){
  try{
    await Desktop.setShortcuts(keys.value)
    message.value='快捷键已保存'
  }catch(error){message.value=String(error)}
}
const version=import.meta.env.VITE_VERSION || '1.4.0'
const sleep=defineModel<number>('sleep',{required:true})
const theme=defineModel<Theme>('theme',{required:true})
const compact=defineModel<boolean>('compact',{required:true})
const artwork=defineModel<boolean>('artwork',{required:true})
const autoScan=defineModel<boolean>('autoScan',{required:true})
const paintMode=defineModel<PaintMode>('paintMode',{required:true})
const menuMode=defineModel<string>('menuMode',{required:true})
const textSize=defineModel<number>('textSize',{required:true})
const bitrate=defineModel<string>('bitrate',{required:true})
const source=defineModel<string>('source',{required:true})
defineProps<{isMac:boolean;sources:Record<string,string>}>()
const emit=defineEmits<{check:[];close:[];directories:[];sound:[]}>()
</script>
<template>
  <div class="scrim modal" @click.self="emit('close')">
    <section class="picker settings">
      <div class="line"><h2>设置</h2><button title="关闭设置" @click="emit('close')"><Icon name="close"/></button></div>
      <div class="swatches">
        <button v-for="(value,key) in themes" :key="key" :aria-pressed="key===theme" @click="theme=key">
          <i :style="{backgroundColor:value.hero}"></i>{{value.name}}
        </button>
      </div>
      <label>定时停止<select v-model.number="sleep">
        <option :value="0">关闭</option><option :value="-1">播完当前歌曲</option>
        <option v-for="n in [15,30,60]" :key="n" :value="n">{{n}} 分钟</option>
      </select></label>
      <label>紧凑列表<input type="checkbox" v-model="compact"></label>
      <label>显示唱片插画<input type="checkbox" v-model="artwork"></label>
      <label v-if="isMac">菜单栏显示<select v-model="menuMode">
        <option value="icon">仅图标</option><option value="title">歌曲名</option><option value="lyrics">实时歌词</option>
      </select></label>
      <label>歌词染色<select v-model="paintMode">
        <option v-for="(label,value) in paintModes" :value="value" :key="value">{{label}}</option>
      </select></label>
      <label>桌面歌词字号<select v-model.number="textSize"><option v-for="n in [18,24,28,32]" :value="n">{{n}} px</option></select></label>
      <label>音源<select v-model="source"><option v-for="(label,key) in sources" :value="key">{{label}}</option></select></label>
      <label>下载音质<select v-model="bitrate"><option v-for="rate in [128,192,320,740,999]" :value="String(rate)">{{rate>320?'无损 '+rate:rate+' kbps'}}</option></select></label>
      <details>
        <summary>全局快捷键</summary>
        <label v-for="(key,i) in keys" :key="i">{{['上一首','播放 / 暂停','下一首'][i]}}
          <input type="text" v-model="keys[i]" @input="message=''" placeholder="留空禁用">
        </label>
        <button @click="saveKeys">保存快捷键</button><small>{{message}}</small>
      </details>
      <label>自动扫描文件夹<input type="checkbox" v-model="autoScan"></label>
      <div class="line"><button @click="emit('directories')">曲库管理</button><button @click="emit('sound')">声音设置</button></div>
      <div class="line"><small>声屿 v{{version}}</small><button @click="emit('check')">检查更新</button></div>
    </section>
  </div>
</template>
<style scoped>
.settings{width:460px;padding:24px}
label,.swatches{display:flex;justify-content:space-between;align-items:center;padding:13px 2px;border-bottom:1px solid var(--line)}
.swatches{padding:4px 0 20px;gap:8px}
.swatches button{flex:1;display:grid;gap:7px;border:1px solid transparent}
.swatches button[aria-pressed=true]{border-color:var(--accent);color:var(--accent)}
.swatches i{width:54px;height:28px;border-radius:6px}
summary{cursor:pointer;padding:14px 0}
input[type=text]{width:235px}
input[type=checkbox]{flex:none;accent-color:var(--accent);width:17px;height:17px}
select{color:var(--peach)}
.line:last-child{margin:18px 0 0}
</style>
