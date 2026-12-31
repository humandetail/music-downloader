<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { Desktop, events } from './mygo'
import { useCollection, matchSongs, type SmartList } from './collection'
import {readBackup} from './backup'
import Settings from './Settings.vue'
import Update from './Update.vue'
import Smart from './Smart.vue'
import {applyTheme,themes,type Theme} from './preferences'
import VolumeKnob from './VolumeKnob.vue'
import Mixer from './Mixer.vue'
import Lyrics from './Lyrics.vue'
import {timedLines,coverColor,mediaTime,paintModes,type Paint,type PaintMode} from './lyricPaint'
import Queue from './Queue.vue'
import Icon from './Icon.vue'
import Records from './Records.vue'
import { modes, usePlayer, type Song } from './player'

import type { Result, Job } from './mygo'

const gdNames:Record<string,string> = {
  netease:'网易云',joox:'JOOX',bilibili:'哔哩哔哩',tencent:'QQ 音乐',kuwo:'酷我',
  tidal:'TIDAL',qobuz:'Qobuz',apple:'Apple Music',ytmusic:'YouTube Music',spotify:'Spotify'
}
const gdStatus=shallowRef<Record<string,boolean>>({netease:true,joox:true,bilibili:true})
const gdOffline=ref(false)
const sources=computed(()=>{
  const labels:Record<string,string>={auto:'自动选择',direct:'网易云直连'}
  const ids=new Set([...Object.keys(gdNames),...Object.keys(gdStatus.value)])
  for(const id of ids){
    const name=Object.hasOwn(gdNames,id)?gdNames[id]:id
    labels[id]=name+' · GD · '+(gdStatus.value[id]?'已开放':'未列为可用')
  }
  return labels
})
async function syncGD(refresh:boolean){
  try{
    const status=await Desktop.gdSources(refresh)
    if(Object.keys(status).length)gdStatus.value=status
    gdOffline.value=false
    if(!Object.hasOwn(sources.value,source.value))source.value='auto'
  }catch{
    gdOffline.value=true
  }
}
const updater = ref<InstanceType<typeof Update>>()
const source = ref('auto')
const health = ref<Record<string,string>>({})
const dirs = ref<string[]>([])
const manage = ref(false)
const tags = ref<Song>()
const index = shallowRef<Song[]>([])
const group = ref<''|'artist'|'album'|'directory'>('')
const groupValue = ref('')
const categories:Record<string,string>={all:'本地曲库',likes:'我喜欢',recent:'最近播放',top:'最多播放',missing:'缺少封面或歌词',invalid:'失效文件',duplicate:'疑似重复',hidden:'已隐藏'}
const preview = new Audio()
const previewId = ref('')
function stopPreview(){
  preview.pause()
  previewId.value=''
}
preview.onended=stopPreview
async function listen(song:Result){
  const stop = previewId.value===song.id
  stopPreview()
  if(stop)return
  previewId.value=song.id
  try{
    const link=await Desktop.preview(song)
    if(previewId.value!==song.id)return
    if(playing.value)toggle()
    preview.volume=muted.value?0:volume.value
    preview.src=link
    await preview.play()
  }catch{
    if(previewId.value===song.id){stopPreview();notify('当前音源无法试听')}
  }
}
const view = ref<'library'|'search'|'jobs'>('library')
const status = ref('')
let toastTimer: number
function notify(message: string) {
  status.value = message
  clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => status.value = '', 4500)
}
const {persist,data,saveRule,removeRule,like,record,createList,membership,restoreCollection} = useCollection(notify)
const section = ref('all')
const lyrics = ref(false)
const floating = ref(false)
const drawer = ref(false)
const editing = shallowRef<Song>()
const listForm = ref(false)
const listName = ref('')
const {outputMode,changeOutput,sleep,power,mixer,backing,separation,switching,toggleKaraoke,effects,bars,nativeAudio,queue,mode:playMode,cycle,insert,editQueue,library,folder,base,current,display,playing,time,duration,volume,muted,
       play,toggle,step,shuffle,seek,sound,save,restore,reconcile} = usePlayer(notify,record)
const connecting = ref(true)
const startupError = ref('')
const filter = ref('')
const sort = ref<'title'|'artist'|''>('')
const mode = ref('song')
const query = ref('')
const bitrate = ref('320')
const theme=ref<Theme>('peach')
const compact=ref(false)
const artwork=ref(true)
const autoScan=ref(true)
const textSize=ref(24)
const isMac=navigator.platform.startsWith('Mac')
const menuMode=ref('lyrics')
const paintMode=ref<PaintMode>('theme')
const albumColor=ref('')
const settings=ref(false)
const prefs=computed(()=>({
  theme:theme.value,compact:compact.value,artwork:artwork.value,
  autoScan:autoScan.value,menuMode:menuMode.value,paintMode:paintMode.value,textSize:textSize.value,source:source.value,bitrate:bitrate.value,
  effects:effects.value
}))
watch(theme,applyTheme,{immediate:true})
const loading = ref(false)
const searchError = ref('')
const results = shallowRef<Result[]>([])
const selected = ref(new Set<string>())
const jobs = shallowRef<Job[]>([])
const more = ref(false)
const keyword = ref('')
let searchMode = ''
let page = 0
let timer: number
const sending = ref(false)
const active = computed(() => new Set(jobs.value.filter(j => ['waiting','running','paused'].includes(j.state)).map(j => j.song.id)))
const byName = computed(() => {
  const local=new Map<string,Song>()
  for(const song of library.value){
    local.set(song.stem,song)
    local.set(song.title+' - '+song.artist,song)
  }
  return local
})
const available = computed(() => results.value.filter(song => !byName.value.has(song.stem) && !active.value.has(song.id)))
const list = computed(() => data.value.lists.find(item => 'list:'+item.name === section.value))
const history = computed(() => new Map(data.value.history.map(item => [item.file,item])))
const rule=computed(()=>data.value.smart.find(s=>'smart:'+s.name===section.value))
const draft=ref<SmartList>()
const previous=ref<SmartList>()
const now=ref(Date.now())
window.setInterval(()=>now.value=Date.now(),60000)
function matching(item:SmartList){
  return matchSongs(item,library.value,data.value.likes,history.value,now.value)
}
function openSmart(item?:SmartList){
  listForm.value=false
  previous.value=item
  draft.value=item?{...item}:{name:'',artist:'',album:'',format:'',minPlays:0,withinDays:0,liked:false,lyrics:false}
}
function submitRule(){
  if(!saveRule(draft.value!,previous.value?.name??''))return
  section.value='smart:'+draft.value!.name
  draft.value=undefined
}
function deleteRule(){
  removeRule(previous.value!.name)
  section.value='all'
  draft.value=undefined
}
const copies=shallowRef<string[][]>()
const comparing=ref(false)
watch(index,()=>copies.value=undefined)
async function compareCopies(){
  comparing.value=true
  const source=index.value
  try{
    const result=await Desktop.copies()
    if(source===index.value)copies.value=result
  }catch(error){notify(String(error))}
  finally{comparing.value=false}
}
const copyGroups=computed(()=>new Map(copies.value?.flatMap((group,i)=>group.map(file=>[file,i+1] as const))))
const sectionSongs = computed(() => {
  if(rule.value)return matching(rule.value)
  if (section.value === 'all') return library.value
  if (section.value === 'top') return library.value.filter(s=>history.value.has(s.file)).sort((a,b)=>history.value.get(b.file)!.count-history.value.get(a.file)!.count)
  if (section.value === 'hidden') return index.value.filter(s=>s.hidden)
  if (section.value === 'invalid') return index.value.filter(s=>s.invalid && !s.hidden)
  if (section.value === 'missing') return library.value.filter(s=>!s.cover || !s.lyrics)
  if (section.value === 'duplicate') {
    if(copies.value){
      const files=new Map(library.value.map(song=>[song.file,song]))
      return copies.value.flat().map(file=>files.get(file)!).filter(Boolean)
    }
    const counts=new Map<string,number>()
    for(const s of library.value){
      const key=s.title+' · '+s.artist
      counts.set(key,(counts.get(key)??0)+1)
    }
    return library.value.filter(s=>counts.get(s.title+' · '+s.artist)!>1)
  }
  const files = new Map(library.value.map(song => [song.file,song]))
  let ids = data.value.likes
  if (section.value === 'recent') ids = data.value.history.map(item => item.file)
  if (list.value) ids = list.value.files
  return ids.map(id => files.get(id)).filter((song): song is Song => !!song)
})
const groups = computed(()=> {
  const key=group.value
  return key ? [...new Set(sectionSongs.value.map(s=>s[key]||'未知'))].sort((a,b)=>a.localeCompare(b,'zh')) : []
})
watch(group,()=>groupValue.value='')
const rows = computed(() => {
  const text = filter.value.trim().toLowerCase()
  const songs = sectionSongs.value.filter(song => {
    if(group.value && groupValue.value && (song[group.value]||'未知')!==groupValue.value)return false
    return [song.title,song.artist,song.album,song.stem].join(' ').toLowerCase().includes(text)
  })
  const key = sort.value
  if (key) songs.sort((a,b) => a[key].localeCompare(b[key],'zh'))
  return songs
})
const size = computed(() => {
  const bytes = library.value.reduce((sum,song) => sum + song.size,0)
  return bytes > 1024**3 ? (bytes/1024**3).toFixed(2)+' GB' : (bytes/1024**2).toFixed(1)+' MB'
})

function applyIndex(songs:Song[]){
  index.value=songs
  library.value=songs.filter(s=>!s.invalid&&!s.hidden)
}
let scanId=0
async function refresh(){
  const id=++scanId
  const songs=await Desktop.library()
  if(id!==scanId)return
  if(JSON.stringify(index.value)===JSON.stringify(songs))return
  applyIndex(songs)
  reconcile(library.value)
}
const pendingBackup=shallowRef<ReturnType<typeof readBackup>>()
async function exportData(playlist:boolean){
  const payload=playlist ? rows.value.map(song=>song.file) : {version:1,collection:data.value}
  try{
    if(await Desktop.exportRecords(playlist,JSON.stringify(payload)))notify('导出完成')
  }catch(error){notify(String(error))}
}
async function importData(playlist:boolean){
  try{
    const result=await Desktop.importRecords(playlist)
    if(!result)return
    if(!playlist){
      pendingBackup.value=readBackup(result.backup)
      return
    }
    if(!result.files.length)return notify('歌单中没有当前曲库的歌曲')
    let name=result.name.trim() || '导入歌单'
    const names=new Set([...data.value.lists,...data.value.smart].map(item=>item.name))
    for(let i=2;names.has(name);i++)name=result.name+' ('+i+')'
    data.value.lists.push({name,files:result.files})
    if(!await persist())return
    section.value='list:'+name
    manage.value=false
    notify('已导入 '+result.files.length+' 首，未匹配 '+result.missing+' 首')
  }catch(error){notify(String(error))}
}
async function restoreBackup(){
  if(!pendingBackup.value)return
  try{
    const replacement=pendingBackup.value
    const key='collection:'+folder.value
    await Desktop.remember('beforeRestore:'+key,JSON.stringify(data.value))
    await Desktop.remember(key,JSON.stringify(replacement))
    if(key!=='collection:'+folder.value)return
    data.value=replacement
    section.value='all'
    manage.value=false
    notify('曲库记录已恢复')
  }catch(error){notify(String(error))}
}
watch(manage,()=>pendingBackup.value=undefined)
async function directory(remove=''){
  try{
    const paths=await Desktop.directory(remove)
    if(paths){dirs.value=paths;await refresh()}
  }catch(e){notify(String(e))}
}
async function editTags(song:Song){
  try{
    await Desktop.edit(song.file,song.title,song.artist,song.album)
    tags.value=undefined
    await refresh()
    notify('标签已保存')
  }catch(e){notify(String(e))}
}
const confirmDelete=ref(false)
const deleting=ref(false)
async function deleteSong(song:Song){
  if(deleting.value)return
  deleting.value=true
  try{
    await Desktop.deleteSong(song.file,song.directory)
    notify('已删除本地歌曲')
  }catch(e){notify(String(e))}
  finally{
    listForm.value=false
    deleting.value=false
    try{await refresh()}catch(e){notify('刷新曲库失败 '+e)}
  }
}
async function hide(song:Song){
  await Desktop.hide(song.file,!song.hidden)
  listForm.value=false
  await refresh()
}
async function control(job:Job,action:string){
  try{await Desktop.control(job.song.id,action);await poll()}catch(e){notify(String(e))}
}
watch([view,playing],()=>{if(view.value!=='search'||playing.value)stopPreview()})
watch([volume,muted],()=>preview.volume=muted.value?0:volume.value)
let checking=false
window.setInterval(async()=>{
  if(checking||!autoScan.value||!folder.value||connecting.value)return
  checking=true
  try{
    if(await Desktop.libraryChanged())await refresh()
  }catch(error){
    notify('扫描曲库失败 '+error)
  }finally{
    checking=false
  }
},12000)

async function connect(choose=false) {
  connecting.value = true
  try {
    await save()
    const info = await Desktop.connect(choose)
    if (!info) return
    dirs.value=info.dirs
    scanId++
    applyIndex(info.songs)
    if(info.recovered.length)notify(info.recovered.join('、')+'损坏，已保留原始记录')
    restoreCollection(info.folder,info.collection)
    section.value = 'all'
    lyrics.value = drawer.value = false
    if (info.unavailable?.length) notify('快捷键被占用 '+info.unavailable.join('、'))
    restore(location.protocol+'//'+location.host,info.folder,library.value,info.session)
    startupError.value = ''
    filter.value = keyword.value = searchError.value = ''
    results.value = []
    selected.value.clear()
    more.value = false
    jobs.value = []
    view.value = 'library'
    await poll(true)
  } catch(error) {
    if(folder.value)notify('切换曲库失败，已保留原曲库 '+error)
    else startupError.value = String(error)
  } finally {
    connecting.value = false
  }
}

async function search(append=false) {
  if (loading.value) return
  if (!append) {
    stopPreview()
    keyword.value = query.value.trim()
    if (!keyword.value) return
    searchMode = mode.value
    view.value = 'search'
    results.value = []
    selected.value.clear()
    page = 0
    more.value = false
  }
  loading.value = true
  searchError.value = ''
  try {
    const found = await Desktop.search(source.value,searchMode,keyword.value,page+1)
    page++
    results.value = [...results.value,...found]
    more.value = found.length === 30 && searchMode === 'song'
  } catch(error) {
    searchError.value = error instanceof Error ? error.message : String(error)
  } finally {
    loading.value = false
    health.value=await Desktop.health()
    if(searchMode==='playlist' && results.value[0]?.source==='direct' && health.value.direct?.startsWith('已加载')){
      notify(health.value.direct+'，音源未返回完整歌单')
    }
  }
}

let pollId=0
async function poll(initial=false) {
  const id=++pollId
  clearTimeout(timer)
  try {
    const latest = await Desktop.jobs()
    if(id!==pollId)return
    const prior=new Map(jobs.value.map(j=>[j.song.id,j.state]))
    const finished=!initial&&latest.some(j=>['done','failed'].includes(j.state)&&prior.get(j.song.id)!==j.state)
    jobs.value = latest
    if (latest.some(j=>['running','waiting'].includes(j.state))) timer = window.setTimeout(()=>poll(),1500)
    if (finished) await refresh()
  } catch(error) {
    notify(String(error))
  }
}

async function enqueue(ids: string[], repair=false) {
  sending.value = true
  try {
    const count=await Desktop.enqueue(repair?[]:results.value.filter(s=>ids.includes(s.id)),bitrate.value,repair?ids:[])
    ids.forEach(id => selected.value.delete(id))
    notify(count?count+' 首已加入队列':'已跳过重复或不支持的歌曲')
    await poll()
  } catch(error) {
    notify(String(error))
  } finally {
    sending.value = false
  }
}

function playRow(song:Song) {
  if (current.value?.file === song.file) toggle()
  else play(song,view.value === 'library' ? rows.value : library.value)
}
function clock(value:number) {
  return Math.floor(value/60)+':'+String(Math.floor(value%60)).padStart(2,'0')
}
function playFromLyric(position:number) {
  const songs = queue.value.length ? queue.value : library.value
  play(songs[0],songs,position)
}
const fetchingLyrics=ref('')
const lyricRevision=ref(0)
const confirmLyrics=ref(false)
watch([display,listForm,lyrics],()=>confirmLyrics.value=false)
async function downloadLyrics(song:Song){
  if(fetchingLyrics.value)return
  if(song.lyrics&&!confirmLyrics.value){
    confirmLyrics.value=true
    return
  }
  confirmLyrics.value=false
  listForm.value=false
  fetchingLyrics.value=song.file
  try{
    await Desktop.downloadLyrics(song.file,song.lyrics)
    await refresh()
    if(display.value?.file===song.file)lyricRevision.value++
    notify('《'+song.title+'》歌词已保存')
  }catch(error){notify('歌词下载失败 '+error)}
  finally{fetchingLyrics.value=''}
}
function lyricAction(song:Song){
  if(fetchingLyrics.value===song.file)return '正在下载歌词…'
  if(!song.lyrics)return '下载歌词'
  return confirmLyrics.value?'确认替换本地歌词':'重新下载歌词'
}
function openList(song?:Song) {
  confirmDelete.value=false
  editing.value = song
  listName.value = ''
  listForm.value = true
}
function submitList() {
  const name = listName.value.trim()
  if (!createList(name, editing.value?.file)) return
  if (!editing.value) section.value = 'list:'+name
  listForm.value = false
  notify('已创建歌单「'+name+'」')
}
watch(()=>display.value?.cover,()=>{albumColor.value=''})
const rawLines=shallowRef<[string,number|null][]>([])
const offset=computed({
  get:()=>data.value.offsets?.[display.value?.file ?? ''] ?? 0,
  set:(ms:number)=>{
    if(!display.value)return
    data.value.offsets ??= {}
    const offsets=data.value.offsets
    if(ms)offsets[display.value.file]=ms
    else delete offsets[display.value.file]
    persist()
  }
})
const lines=computed(()=>timedLines(rawLines.value,duration.value,offset.value))
watch([display,base,lyricRevision],async ([song,url],_,cleanup)=>{
  rawLines.value=[]
  if(!song?.lyrics||!url)return
  const controller=new AbortController()
  cleanup(()=>controller.abort())
  try{
    const response=await fetch(url+'/lyrics?name='+encodeURIComponent(song.file),{signal:controller.signal})
    if(!response.ok)throw Error()
    const rows=await response.json()
    if(!controller.signal.aborted)rawLines.value=rows
  }catch{
    if(!controller.signal.aborted)notify('歌词读取失败')
  }
},{flush:'post'})
const activeLine=computed(()=>{
  let i=-1
  for(const [,stamp] of lines.value){
    if(stamp===null||stamp>time.value*1000)break
    i++
  }
  return i
})
const paint=shallowRef<Paint>()
function syncPaint(){
  const marks=lines.value[activeLine.value]?.[2]
  const accent=themes[theme.value].accent
  const colors=paintMode.value==='flow'?['#74dfff','#e494ff']:[paintMode.value==='album' && albumColor.value || accent]
  paint.value=marks?.length ? {marks,at:time.value*1000,clock:Date.now(),rate:playing.value?effects.value.speed:0,colors} : undefined
}
watch([activeLine,lines,playing,()=>effects.value.speed,paintMode,albumColor,theme],syncPaint,{flush:'post'})
// Correct seeks and clock drift without sending every playback poll to other windows.
watch(time,position=>{
  const p=paint.value
  if(p && Math.abs(position*1000-mediaTime(p))>(p.rate?120:0))syncPaint()
},{flush:'post'})
const currentText=computed(()=>lines.value[activeLine.value]?.[0])
if(isMac){
  watch([menuMode,current,currentText,paint,playing],()=>{
    const song=current.value
    const title=song?.title??''
    const line=menuMode.value==='lyrics' && song && currentText.value
    const text=menuMode.value==='icon'?'':line||title
    Desktop.menuBar(title,song?.artist??'',text,playing.value,line && paint.value?JSON.stringify(paint.value):'')
  },{immediate:true,flush:'post'})
}
watch(floating,show=>Desktop.floating(show))
watch([floating,currentText,display,paint,theme,textSize],()=>{
  if(floating.value)Desktop.caption(JSON.stringify({text:currentText.value||display.value?.title||'声屿',theme:theme.value,size:textSize.value,paint:paint.value}))
},{flush:'post'})
function syncMini() {
  const song = display.value
  Desktop.updateMini(JSON.stringify({
    theme:theme.value,title:song?.title, artist:song?.artist, playing:playing.value,
    cover:song?.cover ? base.value+'/covers?name='+encodeURIComponent(song.cover) : '',
    liked:song && data.value.likes.includes(song.file),
    elapsed:clock(time.value),progress:duration.value ? time.value/duration.value*100 : 0
  }))
}
watch(section, () => { filter.value = ''; sort.value = '';group.value='' })
watch([theme,display, playing, () => Math.floor(time.value), () => data.value.likes.includes(display.value?.file)],syncMini)
events.transport.on(action => {
  power(action)
  if(action==='closeCaption')floating.value=false
  if (action === 'sync') syncMini()
  if (action === 'like' && display.value) like(display.value.file)
  if (action === 'toggle' || (action === 'play' && !playing.value) || (action === 'pause' && playing.value)) toggle()
  if (action === 'next') step(1)
  if (action === 'prev') step(-1)
})
window.addEventListener('keydown', event => {
  if((event.metaKey||event.ctrlKey)&&!document.querySelector('.modal')){
    if(event.code==='KeyF' || event.code==='KeyK'){
      event.preventDefault()
      lyrics.value=drawer.value=false
      const local=event.code==='KeyF'&&view.value==='library'
      const input=document.querySelector<HTMLInputElement>(local?'main .actions input':'header input')
      input?.focus()
      input?.select()
      return
    }
    if(event.code==='Comma'&&folder.value){
      event.preventDefault()
      settings.value=true
      return
    }
  }
  if (event.key === 'Escape') {
    if(settings.value)settings.value=false
    else if(draft.value)draft.value=undefined
    else if(mixer.value)mixer.value=false
    else if(manage.value)manage.value=false
    else if(tags.value)tags.value=undefined
    else if (listForm.value) listForm.value=false
    else if (drawer.value) drawer.value=false
    else lyrics.value=false
  }
  if (event.code==='Space' && !event.repeat && event.target===document.body) {
    event.preventDefault()
    toggle()
  }
})
onMounted(async()=>{
  const saved=await Desktop.preferences().catch(error=>notify(String(error)))
  if(saved){
    try{
      const values:typeof prefs.value={...prefs.value,...JSON.parse(saved)}
      if(!Object.hasOwn(themes,values.theme)||!Array.isArray(values.effects.bands)||values.effects.bands.length!==10||
        !values.effects.bands.every(v=>Number.isFinite(v)&&Math.abs(v)<=12)||!(values.effects.speed>=0.5&&values.effects.speed<=2)){
        throw Error('设置格式无效')
      }
      theme.value=values.theme
      compact.value=values.compact
      artwork.value=values.artwork
      autoScan.value=values.autoScan
      textSize.value=values.textSize
      if(Object.hasOwn(paintModes,values.paintMode))paintMode.value=values.paintMode
      if(['icon','title','lyrics'].includes(values.menuMode))menuMode.value=values.menuMode
      source.value=values.source
      bitrate.value=values.bitrate
      effects.value={...values.effects,widen:values.effects.widen===true}
    }catch{
      await Desktop.remember('recovery:preferences',saved).catch(error=>notify(String(error)))
      notify('设置读取失败，已使用默认设置')
    }
  }
  await syncGD(false)
  void syncGD(true)
  window.setInterval(()=>syncGD(true),24*60*60*1000)
  watch(prefs,value=>Desktop.remember('preferences',JSON.stringify(value)).catch(e=>notify(String(e))),{deep:true})
  await connect()
})
</script>

<template>
  <header>
    <div class="brand"><span class="logo"><Icon name="wave"/></span>声屿</div>
    <nav>
      <button :class="{active:view==='search'}" @click="view='search'"><Icon name="search"/>在线搜索</button>
      <button :class="{active:view==='library'}" @click="view='library'"><Icon name="library"/>本地曲库</button>
      <button :disabled="!folder || connecting" :class="{active:view==='jobs'}" @click="view='jobs';poll()"><Icon name="download"/>下载管理
        <small v-if="active.size" id="pending">{{active.size}}</small>
      </button>
    </nav>
    <form @submit.prevent="search()">
      <select v-model="mode" aria-label="搜索方式"><option value="song">歌曲</option><option value="playlist">歌单</option></select>
      <input v-model="query" title="在线搜索 ⌘K" type="search" required :placeholder="mode==='song'?'搜索歌名、歌手':'歌单 ID 或分享链接'">
      <button class="primary" :disabled="loading || connecting || !base">搜索</button>
    </form>
    <label class="quality" title="下载音质">
      <select v-model="bitrate">
        <option v-for="rate in [128,192,320,740,999]" :key="rate" :value="String(rate)">{{rate>320?'无损 '+rate:rate+' kbps'}}</option>
      </select>
    </label>
    <button title="设置" :disabled="connecting" @click="settings=true"><Icon name="settings"/></button>
  </header>
  <main v-if="connecting" class="empty">正在连接曲库…</main>
  <main v-else-if="startupError" class="empty">
    {{startupError}} <button @click="connect()">重试</button><button @click="connect(true)">选择曲库</button>
  </main>
  <main v-else :class="{dense:compact}">
    <section v-show="view==='library'" class="hero">
      <Records v-if="artwork" :key="theme" :theme="theme"/>
      <h1>{{rule?.name || list?.name || categories[section]}}</h1>
      <p>{{sectionSongs.length}} 首歌曲 <template v-if="section==='all'">· {{size}}</template></p>
      <div class="actions">
        <button :disabled="!rows.length || section==='invalid'" @click="play(rows[0],rows)"><Icon name="play"/>播放全部</button>
        <button :disabled="!library.length" title="随机播放本地曲库" @click="shuffle()"><Icon name="shuffle"/></button>
      </div>
    </section>
    <template v-if="view==='library'">
      <div class="line">
        <div class="tabs">
          <button :class="{active:section==='all'}" @click="section='all'">全部歌曲</button>
          <button :class="{active:section==='likes'}" @click="section='likes'"><Icon name="heart"/>我喜欢</button>
          <button :class="{active:section==='recent'}" @click="section='recent'">最近播放</button>
          <select aria-label="曲库分类" :value="['top','missing','invalid','duplicate','hidden'].includes(section)?section:''" @change="section=($event.target as HTMLSelectElement).value">
            <option value="" disabled>更多分类</option>
            <option v-for="key in ['top','missing','invalid','duplicate','hidden']" :value="key">{{categories[key]}}</option>
          </select>
          <select aria-label="我的歌单" :value="list || rule ? section : ''" @change="section=($event.target as HTMLSelectElement).value">
            <option value="" disabled>我的歌单</option>
            <optgroup v-if="data.smart.length" label="智能歌单">
              <option v-for="item in data.smart" :key="item.name" :value="'smart:'+item.name">{{item.name}}</option>
            </optgroup>
            <option v-for="item in data.lists" :key="item.name" :value="'list:'+item.name">{{item.name}}</option>
          </select>
          <button title="新建歌单" @click="openList()"><Icon name="plus"/></button>
        </div>
        <div class="actions">
          <input v-model="filter" type="search" placeholder="筛选曲库" title="筛选曲库 ⌘F">
          <select v-model="group" aria-label="浏览方式"><option value="">所有分组</option><option value="artist">歌手</option><option value="album">专辑</option><option value="directory">文件夹</option></select>
          <select id="sort" v-model="sort" aria-label="排序">
            <option value="">最近添加</option><option value="title">按歌名</option><option value="artist">按歌手</option>
          </select>
          <button @click="manage=true">管理</button>
          <button id="folder" :title="folder" :disabled="jobs.some(j=>['waiting','running'].includes(j.state)) || loading || sending" @click="connect(true)">
            <Icon name="disk"/>切换曲库
          </button>
        </div>
      </div>
      <div v-if="rule || group || section==='missing' || section==='duplicate'" class="browse">
        <button v-if="rule" @click="openSmart(rule)">编辑规则</button>
        <select v-if="group" v-model="groupValue"><option value="">全部</option><option v-for="value in groups" :key="value">{{value}}</option></select>
        <button v-if="section==='missing'" :disabled="sending" @click="enqueue(rows.map(s=>s.file),true)">批量补全主目录资料</button>
        <template v-if="section==='duplicate'">
          <button v-if="copies" @click="copies=undefined">按歌名和歌手查看</button>
          <button v-else :disabled="comparing" @click="compareCopies">{{comparing?'正在比对…':'比对全库文件内容'}}</button>
          <small>{{copies?copies.length+' 组内容完全相同':'同名同歌手'}} · 可在更多菜单中隐藏</small>
        </template>
      </div>
      <div class="row head local"><span>#</span><span>歌曲</span><span>歌手</span><span>格式</span><span>{{['top','recent'].includes(section)?'播放次数':'大小'}}</span><span>操作</span></div>
      <div v-for="(song,index) in rows" :key="song.file" class="row local" :class="{playing:current?.file===song.file}">
        <span><Icon v-if="playing && current?.file===song.file" name="wave"/><template v-else>{{index+1}}</template></span>
        <button class="track" :disabled="song.invalid" @click="playRow(song)">
          <img v-if="song.cover" loading="lazy" class="cover" alt="" :src="base+'/covers?name='+encodeURIComponent(song.cover)">
          <span v-else class="cover"><Icon name="note"/></span>
          <div :title="song.directory"><b>{{song.title}}</b><small v-if="song.album || section==='duplicate'">{{section==='duplicate'?(copyGroups.has(song.file)?'第 '+copyGroups.get(song.file)+' 组 · ':'')+song.file:song.album}}</small></div>
        </button>
        <span>{{song.artist}}</span><span>{{song.file.split('.').pop()?.toUpperCase()}}</span>
        <span v-if="['top','recent'].includes(section)" :title="new Date(history.get(song.file)!.last).toLocaleString()">{{history.get(song.file)!.count}} 次</span>
        <span v-else>{{(song.size/1024**2).toFixed(1)}} MB</span>
        <div class="rowTools">
        <button :title="data.likes.includes(song.file)?'取消喜欢':'喜欢'" :class="{liked:data.likes.includes(song.file)}" @click="like(song.file)"><Icon :name="data.likes.includes(song.file)?'liked':'heart'"/></button>
        <button title="歌单与队列" @click="openList(song)"><Icon name="more"/></button>
        <button title="播放 / 暂停" :disabled="song.invalid" @click="playRow(song)"><Icon :name="playing && current?.file===song.file?'pause':'play'"/></button>
        </div>
      </div>
      <div v-if="!rows.length" class="empty">{{filter?'没有匹配的歌曲':section==='all'?'曲库为空，请搜索下载或切换到包含 songs 的目录':list?'点击歌曲旁的更多按钮添加歌曲':'暂无歌曲'}}</div>
    </template>
    <template v-else-if="view==='search'">
      <div class="line">
        <h2>{{keyword?'“'+keyword+'” · '+results.length+' 首':'在线搜索'}}</h2>
        <button v-if="available.length" class="primary" :disabled="sending || !selected.size" @click="enqueue([...selected])">下载所选 ({{selected.size}})</button>
      </div>
      <div class="browse" style="flex-wrap:wrap">
        <select v-model="source" aria-label="音源" @change="keyword && search()" :disabled="loading">
          <option v-for="(label,key) in sources" :key="key" :value="key">{{label}}{{health[key] ? " · "+health[key] : ""}}</option>
        </select>
        <small v-if="source==='auto' && results.length">{{sources[results[0].source]}}</small>
        <small>GD 限制为 <strong>5 分钟内最多 50 次请求</strong>。</small>
        <small v-if="gdOffline">同步失败，显示本地名单</small>
      </div>
      <div v-if="results.length" class="row head remote">
        <input type="checkbox" aria-label="全选" :disabled="!available.length"
          :checked="!!available.length && available.every(song=>selected.has(song.id))"
          :indeterminate="!!selected.size && selected.size<available.length"
          @change="selected=new Set(($event.target as HTMLInputElement).checked ? available.map(song=>song.id) : [])">
        <span>歌曲</span><span>歌手</span><span>专辑</span><span>操作</span>
      </div>
      <div v-for="(song,index) in results" :key="index" class="row remote">
        <span v-if="byName.has(song.stem) || active.has(song.id)">{{index+1}}</span>
        <input v-else v-model="selected" type="checkbox" :value="song.id" :aria-label="'选择'+song.title">
        <span>{{song.title}}</span><span>{{song.artist}}</span><span>{{song.album}}</span>
        <small v-if="active.has(song.id)">已入队</small>
        <button v-else-if="byName.has(song.stem)" @click="playRow(byName.get(song.stem)!)">{{playing && current?.stem===song.stem?'暂停':'播放'}}</button>
        <div v-else class="rowTools">
          <button title="试听" @click="listen(song)"><Icon :name="previewId===song.id?'pause':'play'"/></button>
          <button :disabled="sending" title="下载" @click="enqueue([song.id])"><Icon name="download"/></button>
        </div>
      </div>
      <div v-if="loading || searchError || !results.length" class="empty">
        {{loading?'正在请求音源…':searchError || (keyword?'未找到歌曲':'输入歌名、歌手或切换到歌单搜索')}}
      </div>
      <button v-if="more && !loading" id="more" @click="search(true)">加载更多</button>
    </template>
    <template v-else>
      <div class="line"><h2>下载管理 · {{jobs.length}}</h2><span class="path" :title="folder">{{folder}}</span></div>
      <div v-if="!jobs.length" class="empty">暂无下载任务</div>
      <div v-else class="row job head"><span>#</span><span>歌曲</span><span>歌手</span><span>音质</span><span>状态</span><span>操作</span></div>
      <div v-for="(job,index) in jobs" :key="job.song.id" class="row job">
        <span>{{index+1}}</span><span>{{job.song.title}}</span><span>{{job.song.artist}}</span><span>{{job.actual || (job.repair?'补全资料':job.bitrate)}}</span>
        <div class="status" :class="job.state">{{job.message}}</div>
        <div class="rowTools">
          <button v-if="job.state==='done'" @click="view='library'">曲库</button>
          <button v-else-if="['running','waiting'].includes(job.state)" @click="control(job,'pause')">暂停</button>
          <button v-else @click="control(job,'resume')">{{job.state==='paused'?'继续':'重试'}}</button>
          <button v-if="active.has(job.song.id)" @click="control(job,'cancel')">取消</button>
        </div>
      </div>
    </template>
  </main>
  <Smart v-if="draft" v-model="draft" :initial="previous" :count="matching(draft).length" @close="draft=undefined" @save="submitRule" @remove="deleteRule"/>
  <Settings v-model:sleep="sleep" @check="updater?.check()" v-if="settings" v-model:paintMode="paintMode" :is-mac="isMac" v-model:menuMode="menuMode" v-model:theme="theme" v-model:compact="compact" v-model:artwork="artwork"
    v-model:autoScan="autoScan" v-model:textSize="textSize" v-model:source="source" v-model:bitrate="bitrate" :sources="sources"
    @close="settings=false" @directories="settings=false;manage=true" @sound="settings=false;mixer=true"/>
  <Update ref="updater"/>
  <Mixer v-if="mixer" :output-mode="outputMode" @output-mode="changeOutput" :backing="backing" :separation="separation" :switching="switching" @karaoke="toggleKaraoke" v-model="effects" :native="nativeAudio" :song="current" :bars="playing?bars:[]" :time="time" :duration="duration" @seek="seek" @close="mixer=false" @error="notify"/>
  <Lyrics v-model:offset="offset" :paint="paint" :lines="lines" :active="activeLine" v-if="lyrics && display" :song="display" :base="base" :time="time" :liked="data.likes.includes(display.file)"
    @close="lyrics=false" @like="like(display.file)" @seek="current ? seek($event) : playFromLyric($event)">
    <button :disabled="!!fetchingLyrics" @click="downloadLyrics(display)">{{lyricAction(display)}}</button>
  </Lyrics>
  <Queue v-if="drawer" :songs="queue" :current="current" :playing="playing" @close="drawer=false"
    @edit="editQueue" @play="current?.file===$event.file ? toggle() : play($event,queue)"/>
  <div v-if="listForm" class="scrim modal" @click.self="listForm=false">
    <section class="picker">
      <div class="line"><h2>{{editing?.title || '新建歌单'}}</h2><button title="关闭" @click="listForm=false"><Icon name="close"/></button></div>
      <template v-if="editing && confirmDelete">
        <p>{{editing.directory}} · {{editing.file.split(/[\\/]/).pop()}}</p>
        <p>将永久删除音频、关联封面和歌词。其他歌曲共用的文件会保留。此操作无法撤销。</p>
        <div class="line">
          <button :disabled="deleting" @click="confirmDelete=false">取消</button>
          <button class="primary" :disabled="deleting" @click="deleteSong(editing)">永久删除</button>
        </div>
      </template>
      <template v-else-if="editing">
        <button :disabled="editing.file===current?.file" @click="insert(editing,true);listForm=false"><Icon name="next"/>下一首播放</button>
        <button :disabled="editing.file===current?.file" @click="insert(editing,false);listForm=false"><Icon name="queue"/>加入队尾</button>
        <button v-if="!editing.invalid" :disabled="!!fetchingLyrics" @click="downloadLyrics(editing)">{{lyricAction(editing)}}</button>
        <button @click="hide(editing)">{{editing.hidden?'恢复显示':'隐藏歌曲'}}</button>
        <button v-if="/\.(mp3|flac)$/i.test(editing.file)" @click="tags={...editing};listForm=false">编辑标签</button>
        <button :disabled="fetchingLyrics===editing.file" @click="confirmDelete=true">删除本地歌曲</button>
        <div class="lists">
          <button v-for="item in data.lists" :key="item.name" @click="membership(item,editing.file)">
            <span>{{item.name}}</span><small>{{item.files.includes(editing.file)?'移出歌单':'加入歌单'}}</small>
          </button>
        </div>
      </template>
      <button v-if="!editing" @click="openSmart()"><Icon name="wave"/>新建智能歌单</button>
      <form v-if="!confirmDelete" @submit.prevent="submitList">
        <input v-model="listName" required placeholder="新歌单名称" maxlength="40">
        <button class="primary" :disabled="!listName.trim()">{{editing?'创建并加入':'创建'}}</button>
      </form>
    </section>
  </div>
  <div v-if="manage" class="scrim modal" @click.self="manage=false">
    <section class="picker">
      <div class="line"><h2>曲库管理</h2><button @click="manage=false">关闭</button></div>
      <template v-if="pendingBackup">
        <p>将替换当前曲库的收藏、歌单、播放记录和歌词偏移。备份中有 {{pendingBackup.likes.length}} 首收藏、{{pendingBackup.lists.length+pendingBackup.smart.length}} 个歌单、{{pendingBackup.history.length}} 条播放记录。</p>
        <button @click="pendingBackup=undefined">取消</button>
        <button class="primary" @click="restoreBackup">确认替换</button>
      </template>
      <template v-else>
      <p>{{folder}}/songs</p>
      <div v-for="dir in dirs" class="line"><small>{{dir}}</small><button @click="directory(dir)">移出曲库</button></div>
      <button class="primary" @click="directory()">添加文件夹</button>
      <button @click="refresh().then(()=>notify('已刷新曲库')).catch(e=>notify(String(e)))">重新扫描</button>
      <div class="line"><button @click="importData(true)">导入歌单</button><button :disabled="!rows.length" @click="exportData(true)">导出当前列表</button></div>
      <div class="line"><button @click="exportData(false)">备份曲库记录</button><button @click="importData(false)">恢复曲库记录</button></div>
      </template>
    </section>
  </div>
  <div v-if="tags" class="scrim modal" @click.self="tags=undefined">
    <section class="picker fields">
      <h2>编辑标签</h2>
      <label>歌名<input v-model="tags.title"></label>
      <label>歌手<input v-model="tags.artist"></label>
      <label>专辑<input v-model="tags.album"></label>
      <button @click="tags=undefined">取消</button><button class="primary" :disabled="!tags.title.trim()" @click="editTags(tags)">写入文件</button>
    </section>
  </div>
  <footer class="deck">
    <button class="track" title="展开或收起歌词" :disabled="!display" @click="lyrics=!lyrics">
      <img v-if="display?.cover" :key="display.cover" class="cover" crossorigin="anonymous"
        @load="albumColor=coverColor($event.target as HTMLImageElement)" @error="albumColor=''" alt="" :src="base+'/covers?name='+encodeURIComponent(display.cover)">
      <span v-else class="cover"><Icon name="note"/></span>
      <div class="readout"><b>{{display?.title || '暂无歌曲'}}</b><small>{{display?.artist}}</small></div>
      <span v-if="playing && nativeAudio" class="meter" aria-hidden="true">
        <i v-for="(level,i) in bars" :key="i" :style="{height:Math.max(1,Math.round(level*10))*10+'%'}"></i>
      </span>
    </button>
    <div class="center">
      <div class="controls">
        <button :title="modes[playMode]" @click="cycle"><Icon :name="playMode"/></button>
        <button title="上一首" @click="step(-1)"><Icon name="prev"/></button>
        <button id="toggle" title="播放 / 暂停" @click="toggle"><Icon :name="playing?'pause':'play'"/></button>
        <button title="下一首" @click="step(1)"><Icon name="next"/></button>
        <button title="播放队列" :class="{liked:drawer}" @click="drawer=!drawer"><Icon name="queue"/></button>
      </div>
      <div class="progress">
        {{clock(time)}}<input type="range" aria-label="播放进度" :style="{'--played':(duration?time/duration*100:0)+'%'}" :disabled="!duration" :value="time" :max="duration" step=".1" @input="seek(($event.target as HTMLInputElement).valueAsNumber)">{{clock(duration)}}
      </div>
    </div>
    <div class="volume">
      <button title="音效与波形" :class="{liked:mixer}" @click="mixer=true"><Icon name="wave"/></button>
      <button title="桌面歌词" :class="{liked:floating}" @click="floating=!floating">词</button>
      <button title="迷你播放器" @click="Desktop.mini(true)"><Icon name="mini"/></button>
      <button title="静音" @click="sound(volume,!muted)"><Icon :name="muted || !volume?'mute':'volume'"/></button>
      <VolumeKnob :volume="volume" :muted="muted" @change="sound($event,false)"/>
    </div>
  </footer>
  <div v-if="status" id="toast" role="status">{{status}}</div>
</template>
