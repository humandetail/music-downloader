<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { Desktop, events, type Release } from './mygo'

const visible = ref(false)
const checking = ref(false)
const installing = ref(false)
const release = ref<Release>()
const message = ref('')
const progress = ref<number>()
const day = 86400000
const off = events.updateProgress.on(value => { progress.value = value })
let timer: ReturnType<typeof setTimeout>
onMounted(() => {
  const wait = Number(localStorage.getItem('lastUpdateCheck')) + day - Date.now()
  timer = setTimeout(() => check(true), Math.min(day, Math.max(0, wait)))
})
onUnmounted(() => { clearTimeout(timer); off() })

async function check(automatic = false) {
  clearTimeout(timer)
  timer = setTimeout(() => check(true), day)
  if (automatic && visible.value) return
  if (!automatic) visible.value = true
  if (checking.value || installing.value) return
  checking.value = true

  release.value = undefined
  message.value = '正在检查更新…'
  try {
    localStorage.setItem('lastUpdateCheck', String(Date.now()))
    const latest = await Desktop.checkUpdate()
    if (!latest.tag_name) {
      message.value = '已是最新版本'
      return
    }
    release.value = latest
    message.value = ''
    if (automatic && latest.tag_name !== localStorage.getItem('skippedUpdate')) visible.value = true
  } catch (error) {
    message.value = '检查失败，请确认能访问 GitHub。' + String(error)
  } finally {
    checking.value = false
  }
}

function skip() {
  if (release.value) localStorage.setItem('skippedUpdate', release.value.tag_name)
  visible.value = false
}

async function install() {
  if (!release.value || installing.value) return
  installing.value = true
  progress.value = undefined
  message.value = ''
  try {
    await Desktop.installUpdate(release.value.tag_name)
  } catch (error) {
    message.value = String(error)
    installing.value = false
    visible.value = true
  }
}

defineExpose({ check })
</script>

<template>
  <div v-if="visible" class="scrim modal" @click.self="!installing && (visible=false)">
    <section class="picker" role="dialog" aria-modal="true" aria-labelledby="update-title">
      <h2 id="update-title">{{ release ? '发现新版本 ' + release.tag_name : '检查更新' }}</h2>
      <p v-if="release?.body" class="notes">{{ release.body }}</p>
      <p v-if="message" role="status">{{ message }}</p>
      <template v-if="installing">
        <progress :value="progress" max="100"/>
        <p>{{ progress === 100 ? '正在校验并准备重启…' : '正在下载更新 ' + (progress == null ? '' : progress + '%') }}</p>
        <footer><button @click="visible=false">后台下载，完成后重启</button></footer>
      </template>
      <template v-else>
        <p v-if="release">下载完成后将暂停音乐下载、停止播放并重启声屿。</p>
        <footer>
          <button v-if="release" @click="skip">跳过此版本</button>
          <button @click="visible=false">{{ release ? '稍后' : '关闭' }}</button>
          <button v-if="release" class="primary" @click="install">立即更新</button>
        </footer>
      </template>
    </section>
  </div>
</template>

<style scoped>
.modal{z-index:12}
.picker{width:min(460px,90vw)}
.notes{white-space:pre-wrap;max-height:40vh;overflow:auto;user-select:text}
p{margin:16px 0;line-height:1.6}
footer{display:flex;justify-content:flex-end;gap:12px}
footer button:first-child:not(:only-child){margin-right:auto}
progress{width:100%;accent-color:var(--accent);margin-top:16px}
</style>
