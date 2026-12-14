<script setup lang="ts">
const paths = {
 settings:'M4 6h4m4 0h8M4 18h8m4 0h4M4 12h11m4 0h1M8 4v4M15 10v4M12 16v4',
 heart:'M12 21 3 12C-2 5 7 0 12 7c5-7 14-2 9 5Z',
 liked:'M12 21 3 12C-2 5 7 0 12 7c5-7 14-2 9 5Z',
 more:'M4 12h1m6.5 0h1m6.5 0h1',
 queue:'M3 5h17M3 11h10M3 17h8m5-5v9l6-4.5z',
 mini:'M2 4h20v16H2zM12 12h7v5h-7z',
 expand:'M9 4H4v5m11-5h5v5M4 15v5h5m6 0h5v-5',
 close:'M5 5l14 14M19 5 5 19',
 loop:'M3 11V6h17l-3-3m4 10v5H4l3 3',
 one:'M3 11V5h17l-3-3m4 11v6H4l3 3M10 10l2-1v6',
 order:'M3 6h18M3 12h18M3 18h17l-3-3m3 3-3 3',
 grip:'M5 9h14M5 15h14',
 plus:'M12 4v16M4 12h16',
 pin:'M8 3h8l-1 8 4 4H5l4-4zM12 15v7',
 wave:'M2 10v4m4-8v12m4-16v20m4-16v12m4-14v16m4-11v6',
 library:'M3 4v16M8 4v16M13 7v13m3-16 5 15',
 disk:'M5 4h14l3 10v5H2v-5zM2 14h20M6 17h1m3 0h1',
 search:'M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0m-2 6 6 6',
 download:'M12 2v13m-5-5 5 5 5-5M3 16v5h18v-5',
 play:'M6 4v16l14-8z',pause:'M7 5h3v14H7zM14 5h3v14h-3z',
 next:'M5 5v14l11-7zM19 5v14',prev:'M19 5v14L8 12zM5 5v14',
 shuffle:'M3 6h3c5 0 6 12 12 12h3m-3-3 3 3-3 3M3 18h3q2 0 4-3m4-6q2-3 4-3h3m-3-3 3 3-3 3',
 volume:'M3 9h4l5-5v16l-5-5H3zM16 8q4 4 0 8m3-11q7 7 0 14',
 mute:'M3 9h4l5-5v16l-5-5H3zM16 10l5 5m0-5-5 5',
 note:'M9 18V5l11-2v12M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0m11-3a3 3 0 1 1-6 0 3 3 0 0 1 6 0'
}
defineProps<{name: keyof typeof paths}>()
</script>
<template>
  <svg aria-hidden="true" viewBox="0 0 24 24">
    <path :d="paths[name]" :fill="['play','pause','prev','next','liked'].includes(name) ? 'currentColor' : 'none'"/>
  </svg>
</template>
