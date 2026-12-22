import { ref } from 'vue'
import { Desktop, type Song } from './mygo'

interface Playlist { name: string; files: string[] }
export interface SmartList {
  name: string
  artist: string
  album: string
  format: string
  minPlays: number
  withinDays: number
  liked: boolean
  lyrics: boolean
}

export function matchSongs(rule:SmartList,songs:Song[],likes:string[],history:Map<string,{count:number}>,now:number){
  const artist=rule.artist.toLowerCase()
  const album=rule.album.toLowerCase()
  const cutoff=now-rule.withinDays*86400000
  return songs.filter(song=>{
    if(rule.liked&&!likes.includes(song.file))return false
    if(rule.lyrics&&!song.lyrics)return false
    if(rule.format&&!song.file.toLowerCase().endsWith('.'+rule.format))return false
    if(rule.withinDays&&song.added<cutoff)return false
    if((history.get(song.file)?.count??0)<rule.minPlays)return false
    return song.artist.toLowerCase().includes(artist)&&song.album.toLowerCase().includes(album)
  })
}
export interface Collection {
  offsets?: Record<string,number>
  smart:SmartList[]
  likes: string[]
  lists: Playlist[]
  history: { file: string; count: number; last: number }[]
}

export function useCollection(notify: (text: string) => void) {
  const data = ref<Collection>({ likes: [], lists: [], history: [], smart:[] })
  let key = ''

  function restoreCollection(folder: string, saved: string | null) {
    key = 'collection:' + folder
    data.value = saved ? {smart:[],...JSON.parse(saved)} : { likes: [], lists: [], history: [], smart:[] }
  }

  function persist() {
    return Desktop.remember(key, JSON.stringify(data.value))
      .then(()=>true,error=>{
        notify('曲库记录保存失败 ' + error)
        return false
      })
  }

  function like(file: string) {
    const likes = data.value.likes
    const index = likes.indexOf(file)
    if (index < 0) likes.unshift(file)
    else likes.splice(index, 1)
    persist()
  }

  function record(file: string) {
    const history = data.value.history
    const index = history.findIndex(item => item.file === file)
    const count = index < 0 ? 0 : history.splice(index, 1)[0].count
    history.unshift({ file, count: count + 1, last: Date.now() })
    persist()
  }

  function saveRule(rule:SmartList,previous:string){
    const name=rule.name.trim()
    if(!name||data.value.lists.some(item=>item.name===name)||data.value.smart.some(item=>item.name===name&&name!==previous)){
      notify('请使用未占用的歌单名')
      return false
    }
    const index=data.value.smart.findIndex(item=>item.name===previous)
    const next={...rule,name}
    if(index===-1)data.value.smart.push(next)
    else data.value.smart[index]=next
    persist()
    return true
  }
  function removeRule(name:string){
    data.value.smart=data.value.smart.filter(item=>item.name!==name)
    persist()
  }
  function createList(name: string, file?: string) {
    if (!name || data.value.smart.some(item=>item.name===name) || data.value.lists.some(list => list.name === name)) {
      notify('请使用未占用的歌单名')
      return false
    }
    data.value.lists.push({ name, files: file ? [file] : [] })
    persist()
    return true
  }

  function membership(list: Playlist, file: string) {
    const index = list.files.indexOf(file)
    if (index < 0) list.files.push(file)
    else list.files.splice(index, 1)
    persist()
  }
  return { persist, data, saveRule, removeRule, like, record, createList, membership, restoreCollection }
}
