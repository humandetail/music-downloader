// node --experimental-strip-types --test tests/lyricPaint.mjs
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {cursor,timedLines,letters,mediaTime} from '../src/lyricPaint.ts'

test('ordinary lines use grapheme clusters and stop at the next line',()=>{
  const [[text,,marks]]=timedLines([['风👩‍🎤é',1000],['雨',4000]],10)
  assert.equal(letters(text).length,3)
  assert.deepEqual(marks,[1000,2000,3000,4000])
  assert.equal(cursor(marks,2500),1.5)
  assert.equal(cursor(marks,900),0)
  assert.equal(cursor(marks,6000),3)
})

test('enhanced LRC keeps explicit starts, word boundaries and end markers',()=>{
  const [[text,,marks]]=timedLines([['<01:02.5>春风<01:03.10>来<01:05.005>',62000]],70)
  assert.equal(text,'春风来')
  assert.deepEqual(marks,[62500,62800,63100,65005])
  assert.equal(cursor(marks,63100),2)
  assert.equal(cursor(marks,62800),1)
})

test('plain text stays static, long instrumental gaps do not stretch a short line',()=>{
  assert.deepEqual(timedLines([['没有时间',null]],50),[['没有时间',null,[]]])
  assert.deepEqual(timedLines([['夜',0]],50)[0][2],[0,4000])
})

test('pause, double speed and backward seeks use the player clock',()=>{
  const paint={marks:[1000,2000,3000],clock:100,at:2000,rate:0}
  assert.equal(mediaTime(paint,600),2000)
  paint.rate=2
  assert.equal(cursor(paint.marks,mediaTime(paint,350)),1.5)
  paint.at=1000
  paint.clock=350
  assert.equal(cursor(paint.marks,mediaTime(paint,350)),0)
})

test('offset moves enhanced line and glyph times together',()=>{
  const rows=[['<00:01.0>风<00:02.0>',1000],['plain',null]]
  assert.deepEqual(timedLines(rows,10,-200),[['风',800,[800,1800]],['plain',null,[]]])
})
