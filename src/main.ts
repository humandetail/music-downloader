import { createApp } from 'vue'
import App from './App.vue'
import Caption from './Caption.vue'
import Mini from './Mini.vue'
import './style.css'
import './player.css'

createApp(location.pathname === '/caption' ? Caption : location.pathname === '/mini' ? Mini : App).mount('#app')
