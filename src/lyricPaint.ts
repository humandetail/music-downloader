export type LyricLine = [string, number|null, number[]]
export type Paint = {marks:number[]; at:number; clock:number; rate:number; colors:string[]}
export const paintModes = {theme:'主题色', album:'专辑色', flow:'流光渐变'}
export type PaintMode = keyof typeof paintModes

const segmenter = new Intl.Segmenter(undefined,{granularity:'grapheme'})
export function letters(text:string) {
  return Array.from(segmenter.segment(text), part=>part.segment)
}

// Enhanced LRC marks the start of a word or the end of the last word.
// Interpolate the glyphs between explicit timestamps, including ordinary LRC.
export function timedLines(rows:[string,number|null][], duration:number, offset=0):LyricLine[] {
  return rows.map(([raw,start],index)=>{
    if(start===null)return [raw,null,[]]
    const anchors = new Map<number,number>([[0,start]])
    let text='', last=start, from=0
    for(const match of raw.matchAll(/<(\d+):(\d{1,2})(?:[.:](\d+))?>/g)){
      text+=raw.slice(from,match.index)
      from=match.index+match[0].length
      const stamp=Number(match[1])*60000+Number(match[2])*1000+Number(((match[3]??'')+'000').slice(0,3))
      if(stamp>=last){
        anchors.set(letters(text).length,stamp)
        last=stamp
      }
    }
    text+=raw.slice(from)
    const count=letters(text).length
    if(!count)return [text,start+offset,[]]
    const next=rows[index+1]?.[1]??duration*1000
    const end=next>last ? Math.min(next,last+Math.max(4000,count*500)) : last+Math.max(1000,count*280)
    if(!anchors.has(count))anchors.set(count,end)
    const marks:number[]=[]
    let pos=0
    for(const [stop,stamp] of anchors){
      for(let i=pos+1;i<stop;i++)marks.push(marks[pos]+(stamp-marks[pos])*(i-pos)/(stop-pos))
      marks.push(stamp)
      pos=stop
    }
    return [text,start+offset,offset ? marks.map(mark=>mark+offset) : marks]
  })
}

export function mediaTime(paint:Paint, now=Date.now()) {
  return paint.at+(now-paint.clock)*paint.rate
}

export function cursor(marks:number[], at:number) {
  const i=marks.findIndex(t=>t>at)
  if(i<0)return marks.length-1
  if(!i)return 0
  return i-1+(at-marks[i-1])/(marks[i]-marks[i-1])
}

export function coverColor(image:HTMLImageElement) {
  const canvas=document.createElement('canvas')
  canvas.width=canvas.height=24
  const ctx=canvas.getContext('2d')!
  ctx.drawImage(image,0,0,24,24)
  const pixels=ctx.getImageData(0,0,24,24).data
  const buckets=new Map<number,number[]>()
  for(let i=0;i<pixels.length;i+=4){
    const [r,g,b,a]=pixels.subarray(i,i+4)
    if(a<128 || Math.max(r,g,b)-Math.min(r,g,b)<24)continue
    const key=(r>>5)*64+(g>>5)*8+(b>>5)
    const bin=buckets.get(key)??[0,0,0,0]
    bin[0]++;bin[1]+=r;bin[2]+=g;bin[3]+=b
    buckets.set(key,bin)
  }
  const dominant=Array.from(buckets.values()).sort((a,b)=>b[0]-a[0])[0]
  if(!dominant)return ''
  const rgb=dominant.slice(1)
  const peak=Math.max(...rgb)
  return '#'+rgb.map(v=>Math.round(112+136*v/peak).toString(16)).join('')
}
