import { computed, ref, shallowRef, watch } from 'vue'
import { Desktop, events } from './mygo'

import type { Song, Effects } from './mygo'
export type { Song }

export const modes = { loop:'列表循环', one:'单曲循环', order:'顺序播放', shuffle:'随机播放' }
type Mode = keyof typeof modes

interface Session {
  mode?: Mode
  previous?: string[]
  upcoming?: string[]
  original?: string[]
  queue: string[]
  file?: string
  position: number
  volume: number
  muted: boolean
}

export function usePlayer(notify: (message: string) => void, record: (file: string) => void) {
  const audio = new Audio()
  const effects = ref<Effects>({speed:1,fade:0,bands:Array(10).fill(0),normalize:false,widen:false})
  const mixer=ref(false)
  const bars = shallowRef<number[]>([])
  const outputMode=ref('')
  async function changeOutput(mode:string){
    try{
      await Desktop.playbackOutput(mode)
      outputMode.value=mode
      if(mode)effects.value.speed=1
      if(current.value && native)await load(current.value,time.value,playing.value,counted)
    }catch(error){notify(String(error))}
  }
  events.outputError.on(error=>{
    if(error.id!==generation)return
    if(playing.value)toggle()
    notify(error.message)
  })
  const nativeAudio = ref(false)
  watch(effects,settings=>{
    audio.playbackRate=settings.speed
    Desktop.effects(settings)
  },{deep:true})
  const current = shallowRef<Song>()
  const playing = ref(false)
  const time = ref(0)
  const duration = ref(0)
  const volume = ref(0.8)
  const muted = ref(false)
  const folder = ref('')
  const base = ref('')
  const library = shallowRef<Song[]>([])
  const queue = shallowRef<Song[]>([])
  const display = computed(() => current.value ?? queue.value[0] ?? library.value[0])
  const mode = ref<Mode>('loop')
  let previous: Song[] = []
  let upcoming: Song[] = []
  const sleep = ref(0)
  let deadline = 0
  let timeout = 0
  function expire() {
    suspended=false
    sleep.value = 0
    if (playing.value) toggle()
    notify('定时播放已结束')
  }
  watch(sleep, minutes => {
    window.clearTimeout(timeout)
    deadline = minutes > 0 ? Date.now() + minutes * 60000 : 0
    if (deadline) timeout = window.setTimeout(expire, minutes * 60000)
  })
  let route = ''
  let suspended = false
  async function power(action:string) {
    if (action === 'suspend') {
      suspended = playing.value
      if (playing.value) toggle()
    } else if (action === 'resume') {
      const output=await Desktop.route()
      if (deadline && Date.now() >= deadline) expire()
      else if (suspended && !playing.value && output===route) toggle()
      suspended = false
    } else if (action === 'disconnect') {
      suspended = false
      if (playing.value) toggle()
    }
  }
  let counted = false
  let lastSaved = 0

  let pendingSave=Promise.resolve()
  async function save() {
    if (!folder.value) return
    const session: Session = {
      mode: mode.value,
      previous: previous.map(song=>song.file),
      upcoming: upcoming.map(song=>song.file),
      queue: queue.value.map(song => song.file),
      file: current.value?.file,
      position: time.value,
      volume: volume.value,
      muted: muted.value
    }
    lastSaved = Date.now()
    const key=folder.value
    const snapshot=JSON.stringify(session)
    pendingSave=pendingSave.then(()=>Desktop.remember(key,snapshot))
      .catch(error => notify('播放状态保存失败 ' + error))
    await pendingSave
  }

  let generation = 0
  let native = false
  let loading = false
  let poll = 0
  let revision = 0
  let playback=0

  const backing=ref(false)
  const separation=shallowRef<{title:string;progress:number}>()
  const switching=ref(false)
  let request=0

  async function cancelKaraoke(){
    request++
    separation.value=undefined
    await Desktop.cancelKaraoke()
  }

  async function toggleKaraoke(){
    if(separation.value){
      await cancelKaraoke()
      return
    }
    const song=current.value
    if(!song || !native || switching.value)return
    const id=generation
    const ticket=++request
    const enable=!backing.value
    try{
      if(enable){
        separation.value={title:song.title,progress:0}
        while(ticket===request){
          const progress=await Desktop.karaoke(song.file)
          if(ticket!==request)return
          if(progress===100)break
          separation.value={title:song.title,progress}
          await new Promise(resolve=>window.setTimeout(resolve,1000))
        }
        if(ticket!==request)return
        separation.value=undefined
        if(id!==generation || current.value?.file!==song.file){
          notify('伴奏已保存 · '+song.title)
          return
        }
      }
      switching.value=true
      await Desktop.switchBacking(song.file,id,enable)
      if(id!==generation || current.value?.file!==song.file)return
      revision++
      backing.value=enable
      prepare()
      notify(enable?'已切换到伴奏':'已切换到原唱')
    }catch(error){
      if(ticket===request)notify(String(error))
    }finally{
      if(ticket===request){
        switching.value=false
        separation.value=undefined
      }
    }
  }

  function prepare(){
    if(!native || !current.value)return
    const i=queue.value.findIndex(s=>s.file===current.value?.file)
    const next=upcoming[0]??queue.value[i+1]??(mode.value==='loop'?queue.value[0]:undefined)
    const file=sleep.value===-1||mode.value==='one'||mode.value==='shuffle'||next===current.value?'':next?.file??''
    Desktop.prepare(generation,file)
  }
  watch([queue,mode,sleep],prepare)

  function reset() {
    backing.value=false
    nativeAudio.value=false
    bars.value=[]
    playback++
    generation++
    window.clearTimeout(poll)
    playing.value = false
    counted = false
    native = false
    loading = false
    audio.onloadedmetadata = null
    audio.pause()
    audio.removeAttribute('src')
    audio.load()
  }

  async function load(song: Song, position = 0, autoplay = false, alreadyCounted = false) {
    reset()
    counted=alreadyCounted
    const id = generation
    current.value = song
    time.value = position
    duration.value = 0
    loading = true
    try {
      const length = await Desktop.load(song.file, id, position, muted.value ? 0 : volume.value)
      if (id !== generation) return
      native = length >= 0
      if (native) {
        if(length>0 && position>=length)time.value=0
        duration.value = length
        nativeAudio.value=true
        prepare()
      } else {
        audio.defaultPlaybackRate=effects.value.speed
        audio.src = base.value + '/songs?name=' + encodeURIComponent(song.file)
        audio.onloadedmetadata = () => {
          duration.value = audio.duration
          if (position > 0 && position < audio.duration) audio.currentTime = position
          publish()
        }
      }
      loading = false
      publish()
      if (autoplay) resume()
    } catch (error) {
      if (id !== generation) return
      loading = false
      notify('打开歌曲失败 ' + error)
    }
  }

  function restore(url: string, directory: string, songs: Song[], session: string | null) {
    reset()
    if(separation.value)void cancelKaraoke()
    base.value = url
    folder.value = directory
    library.value = songs
    current.value = undefined
    duration.value = time.value = 0
    const saved: Session = session ? JSON.parse(session) : {queue:[],volume:0.8,muted:false,position:0}
    volume.value = audio.volume = saved.volume
    muted.value = audio.muted = saved.muted
    const files = new Map(songs.map(song => [song.file, song]))
    const resolve = (names: string[]) => names.map(file => files.get(file)).filter((song): song is Song => !!song)
    mode.value = saved.mode ?? 'loop'
    queue.value = resolve(mode.value === 'shuffle' ? saved.original ?? saved.queue : saved.queue)
    previous = resolve(saved.previous ?? [])
    upcoming = resolve(saved.upcoming ?? [])
    suspended = false
    sleep.value = 0
    const last = saved.file ? files.get(saved.file) : undefined
    if (last) load(last, saved.position)
    else {
      Desktop.load('',generation,0,0)
      publish()
    }
  }

  function reconcile(songs:Song[]){
    const available=new Map(songs.map(song=>[song.file,song]))
    const update=(items:Song[])=>items.map(song=>available.get(song.file)).filter((song):song is Song=>!!song)
    previous=update(previous)
    upcoming=update(upcoming)
    const remaining=update(queue.value)
    if(current.value&&!available.has(current.value.file)){
      editQueue(remaining)
      return
    }
    if(current.value)current.value=available.get(current.value.file)
    queue.value=remaining
  }

  function play(song: Song, songs: Song[], position = 0) {
    if (mode.value === 'shuffle' && counted && current.value && current.value.file !== song.file) {
      previous.push(current.value)
      if (previous.length > 100) previous.shift()
    }
    if(songs!==queue.value && songs!==library.value)upcoming=[]
    upcoming = upcoming.filter(item => item.file !== song.file)
    queue.value = songs
    load(song,position,true)
  }

  async function resume() {
    const id = generation
    const run=++playback
    try {
      const initialRoute=await Desktop.route()
      if (run!==playback) return
      route=initialRoute
      if (native) await Desktop.audio(id, 'play', 0)
      else await audio.play()
      if (run!==playback) return
      playing.value = true
      if (!counted && current.value) {
        record(current.value.file)
        counted = true
      }
      window.clearTimeout(poll)
      let checkRouteAt=0
      const tick=async()=>{
        const now=Date.now()
        const output=now>=checkRouteAt ? await Desktop.route() : route
        if(now>=checkRouteAt)checkRouteAt=now+250
        if(run!==playback)return
        if(route && output!==route){
          power('disconnect')
          notify('输出设备已更换，播放已暂停')
          return
        }
        route=output
        const requested=revision
        const cursor = native ? await Desktop.cursor(id,mixer.value || (!document.hidden && window.innerWidth > 1050)) : null
        if (run!==playback) return
        poll=window.setTimeout(tick,mixer.value?100:250)
        if(requested!==revision)return
        if(cursor){
          bars.value=cursor.bars
          time.value=cursor.position
          if(cursor.file!==current.value?.file){
            const song=queue.value.find(s=>s.file===cursor.file)
            if(song){
              upcoming=upcoming.filter(item=>item.file!==song.file)
              backing.value=false
              current.value=song
              duration.value=cursor.duration
              record(song.file)
              prepare()
              publish()
              save()
            }
          }
        }else if(!native)time.value=audio.currentTime
        if (Date.now() - lastSaved > 2500) save()
      }
      poll=window.setTimeout(tick,100)
      publish()
      save()
    } catch (error) {
      if (id === generation) notify('无法播放 ' + error)
    }
  }

  function toggle() {
    if (loading) return
    if (!current.value) {
      if (mode.value === 'shuffle') return shuffle()
      const songs = queue.value.length ? queue.value : library.value
      if (songs.length) play(songs[0], songs)
    } else if (!playing.value) resume()
    else {
      if (native) Desktop.audio(generation, 'pause', 0)
      else audio.pause()
      playback++
      playing.value = false
      window.clearTimeout(poll)
      publish()
      save()
    }
  }

  function step(offset: number) {
    if (offset > 0 && upcoming.length) {
      play(upcoming[0], queue.value)
      return
    }
    if (mode.value === 'shuffle') {
      if (offset > 0) return shuffle()
      const last = previous.pop()
      if (last) {
        if(!queue.value.some(song=>song.file===last.file))queue.value=library.value
        load(last,0,true)
      }
      else notify('没有更早播放的歌曲')
      return
    }
    const songs = queue.value.length ? queue.value : library.value
    if (!songs.length) return
    const index = songs.findIndex(song => song.file === current.value?.file)
    let next = (index + offset + songs.length) % songs.length
    if (index < 0) next = offset > 0 ? 0 : songs.length - 1
    play(songs[next], songs)
  }

  function shuffle() {
    const songs = library.value
    if (!songs.length) return
    mode.value = 'shuffle'
    const currentIndex = songs.findIndex(song => song.file === current.value?.file)
    const skipCurrent = currentIndex >= 0 && songs.length > 1
    const index = Math.floor(Math.random() * (skipCurrent ? songs.length - 1 : songs.length))
    play(songs[skipCurrent && index >= currentIndex ? index + 1 : index], songs)
  }

  function cycle() {
    const names = Object.keys(modes) as Mode[]
    const next = names[(names.indexOf(mode.value) + 1) % names.length]
    previous = []
    mode.value = next
    notify(modes[next])
    save()
  }

  function editQueue(songs: Song[]) {
    const index = queue.value.findIndex(song => song.file === current.value?.file)
    const retained = new Set(songs.map(song=>song.file))
    upcoming = upcoming.filter(song=>retained.has(song.file))
    queue.value = songs
    if (index >= 0 && !songs.some(song => song.file === current.value?.file)) {
      if (songs.length) {
        load(songs[index % songs.length],0,playing.value)
      } else {
        reset()
        current.value = undefined
        Desktop.load('',generation,0,0)
        time.value = duration.value = 0
        publish()
      }
    }
    save()
  }

  function insert(song: Song, next: boolean) {
    if (current.value?.file === song.file) return
    const songs = queue.value.filter(item => item.file !== song.file)
    const index = songs.findIndex(item => item.file === current.value?.file)
    upcoming = upcoming.filter(item=>item.file!==song.file)
    if (next && current.value) upcoming.unshift(song)
    songs.splice(next ? index + 1 : songs.length, 0, song)
    editQueue(songs)
    notify(next ? '已设为下一首' : '已加入播放队列')
  }

  function publish() {
    const song = current.value
    Desktop.publish(song?.title ?? '',song?.artist ?? '',time.value,duration.value,playing.value)
  }

  function seek(position: number) {
    if (!current.value) return
    revision++
    time.value = position
    if (native) Desktop.audio(generation,'seek',position)
    else audio.currentTime = position
    publish()
    save()
  }

  function sound(level: number, silent: boolean) {
    volume.value = audio.volume = level
    muted.value = audio.muted = silent
    if (native) Desktop.audio(generation,'volume',silent ? 0 : level)
    save()
  }

  function finish() {
    playback++
    window.clearTimeout(poll)
    playing.value = false
    if (sleep.value === -1) {
      sleep.value = 0
      counted = false
      seek(0)
    } else if (upcoming.length) step(1)
    else if (mode.value === 'one') {
      counted = false
      seek(0)
      resume()
    } else if (mode.value === 'order' && queue.value.at(-1)?.file === current.value?.file) {
      counted = false
      seek(0)
    } else step(1)
  }
  audio.onended = finish
  events.ended.on(id => { if (id === generation) finish() })
  events.scrub.on(seek)
  document.addEventListener('visibilitychange', () => { if (document.hidden) save() })
  return { outputMode, changeOutput, sleep, power, mixer, backing, separation, switching, toggleKaraoke, effects, bars, nativeAudio, library, folder, base, current, display, playing, time, duration, volume, muted,
    queue, mode, cycle, insert, editQueue, play, toggle, step, shuffle, seek, sound, save, restore, reconcile }
}
