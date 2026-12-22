import {test} from 'node:test'
import assert from 'node:assert/strict'
import {registerHooks} from 'node:module'
import {readBackup} from '../src/backup.ts'

const hooks=registerHooks({resolve(name,context,next){
  if(name==='./mygo')return {shortCircuit:true,url:'data:text/javascript,export const {Desktop,events}=globalThis.bridge'}
  return next(name,context)
}})
const handlers={}
let id, prepared, saved, route, timeout
globalThis.bridge={
  events:new Proxy({},{get:(_,key)=>({on:handler=>handlers[key]=handler})}),
  Desktop:{
    load:(_,generation)=>{id=generation;return 120},
    route:()=>route, prepare:(_,file)=>prepared=file, audio(){}, publish(){},
    remember:async(_,text)=>saved=text
  }
}
globalThis.window={setTimeout(fn,ms){if(ms>=60000)timeout=fn},clearTimeout(){}}
globalThis.document={addEventListener(){},createElement(){}}
globalThis.Audio=class{pause(){} removeAttribute(){} load(){}}
const {usePlayer}=await import('../src/player.ts')
hooks.deregister()
const songs=['a','b','c'].map(file=>({file}))
const tick=()=>new Promise(r=>setImmediate(r))
function player(){
  route='headphones'
  const p=usePlayer(()=>{},()=>{})
  p.restore('','library',songs,null)
  return p
}

test('shuffle draws from live library, remembers actual plays and consumes requests once',async t=>{
  const p=player()
  p.play(songs[0],[songs[0]])
  await tick()
  t.mock.method(Math,'random',()=>0.99)
  p.shuffle()
  await tick()
  assert.equal(p.current.value.file,'c')
  assert.equal(prepared,'')
  p.insert(songs[1],true)
  await p.save()
  p.restore('','library',songs,saved)
  await tick()
  p.toggle()
  await tick()
  handlers.ended(id)
  await tick()
  assert.equal(p.current.value.file,'b')
  p.step(-1)
  await tick()
  assert.equal(p.current.value.file,'c')
  p.step(-1)
  await tick()
  assert.equal(p.current.value.file,'a')
  p.library.value=[...songs,{file:'d'}]
  p.step(1)
  await tick()
  assert.equal(p.current.value.file,'d')
})

test('end timer suppresses gapless preload, repeat and requests',async()=>{
  const p=player()
  p.play(songs[0],songs)
  await tick()
  assert.equal(prepared,'b')
  p.sleep.value=-1
  await tick()
  assert.equal(prepared,'')
  p.cycle()
  p.insert(songs[2],true)
  handlers.ended(id)
  await tick()
  assert.equal(p.playing.value,false)
  assert.equal(p.current.value.file,'a')
  assert.equal(p.sleep.value,0)
  p.toggle()
  await tick()
  handlers.ended(id)
  await tick()
  assert.equal(p.current.value.file,'c')
})

test('resume requires prior playback, unchanged output and unexpired timer',async()=>{
  const p=player()
  p.toggle()
  await tick()
  await p.power('suspend')
  assert.equal(p.playing.value,false)
  await p.power('resume')
  await tick()
  assert.equal(p.playing.value,true)
  await p.power('suspend')
  route='speaker'
  await p.power('resume')
  await tick()
  assert.equal(p.playing.value,false)
  p.toggle()
  p.sleep.value=15
  await tick()
  timeout()
  assert.equal(p.playing.value,false)
})

test('backup rejects invalid records before replacement',()=>{
  const collection={likes:['a'],history:[],lists:[],smart:[],offsets:{a:100}}
  const restore=()=>readBackup(JSON.stringify({version:1,collection}))
  assert.deepEqual(restore(),collection)
  collection.lists.push({name:'broken',files:[null]})
  assert.throws(restore)
})
