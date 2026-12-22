import type {Collection} from './collection'

function strings(value:unknown):value is string[]{
  return Array.isArray(value) && value.every(item=>typeof item==='string')
}
export function readBackup(text:string):Collection {
  const {version,collection:c}=JSON.parse(text)
  const natural=(n:number)=>Number.isSafeInteger(n)&&n>=0
  if(version!==1 || !c || !strings(c.likes) ||
    !Array.isArray(c.lists) || !c.lists.every((l:any)=>typeof l?.name==='string' && strings(l.files)) ||
    !Array.isArray(c.history) || !c.history.every((h:any)=>typeof h?.file==='string' && natural(h.last) && natural(h.count)) ||
    !Array.isArray(c.smart) || !c.smart.every((r:any)=>[r?.name,r?.artist,r?.album,r?.format].every(v=>typeof v==='string') &&
      natural(r.minPlays)&&natural(r.withinDays)&&typeof r.liked==='boolean'&&typeof r.lyrics==='boolean') ||
    (c.offsets!==undefined && (!c.offsets || typeof c.offsets!=='object'||Array.isArray(c.offsets)||!Object.values(c.offsets).every(Number.isSafeInteger)))
  ) throw Error('曲库备份格式无效')
  const names=[...c.lists,...c.smart].map(l=>l.name.trim())
  if(names.includes('')||new Set(names).size!==names.length)throw Error('歌单名称为空或重复')
  return c
}
