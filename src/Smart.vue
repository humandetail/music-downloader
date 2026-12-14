<script setup lang="ts">
import {ref} from 'vue'
import type {SmartList} from './collection'
import Icon from './Icon.vue'
const props=defineProps<{initial?:SmartList;count:number}>()
const rule=defineModel<SmartList>({required:true})
const emit=defineEmits<{save:[];remove:[];close:[]}>()
const confirming=ref(false)
</script>
<template>
  <div class="scrim modal" @click.self="emit('close')">
    <section class="picker fields smart">
      <div class="line"><h2>智能歌单</h2><button title="关闭" @click="emit('close')"><Icon name="close"/></button></div>
      <form @submit.prevent="emit('save')">
        <label>名称<input required v-model.trim="rule.name" maxlength="40" placeholder="例如，最近收藏的华语歌"></label>
        <label>歌手<input v-model.trim="rule.artist" placeholder="包含关键词"></label>
        <label>专辑<input v-model.trim="rule.album" placeholder="包含关键词"></label>
        <label>格式<select v-model="rule.format"><option value="">不限</option><option v-for="type in ['mp3','flac','m4a','ogg','wav','aac','opus']" :value="type">{{type.toUpperCase()}}</option></select></label>
        <label>播放次数<input type="number" required min="0" v-model.number="rule.minPlays">次以上</label>
        <label>添加时间<select v-model.number="rule.withinDays"><option :value="0">不限</option><option v-for="days in [7,30,90,365]" :value="days">最近 {{days}} 天</option></select></label>
        <div class="line">
          <label><input type="checkbox" v-model="rule.liked">我喜欢</label>
          <label><input type="checkbox" v-model="rule.lyrics">有歌词</label>
        </div>
        <div class="line">
          <small>符合全部条件的歌曲 · {{count}} 首</small>
          <button class="primary" :disabled="!rule.name">保存</button>
        </div>
      </form>
      <button v-if="props.initial" @click="confirming?emit('remove'):confirming=true">{{confirming?'确认删除歌单，保留文件':'删除歌单'}}</button>
    </section>
  </div>
</template>
<style scoped>
.smart{width:440px}
form{display:block;border:0;padding:0;background:none;color:var(--ink)}
label{justify-content:space-between}
select{min-width:150px}
input[type=checkbox]{flex:none;accent-color:var(--accent)}
.line label{margin:0;gap:6px}
</style>
