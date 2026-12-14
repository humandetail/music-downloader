export const themes = {
  peach: {name:'粉橙',hero:'#ffab96',accent:'#ff927c',discs:['#211d1e','#ff7898','#ff812e']},
  rose: {name:'玫瑰',hero:'#ffa9b8',accent:'#ff91aa',discs:['#291b23','#f95779','#f6c6a1']},
  apricot: {name:'杏黄',hero:'#ffc584',accent:'#ffad60',discs:['#241d1a','#ee7144','#ffd976']},
  mint: {name:'薄荷',hero:'#9fd8bd',accent:'#80dab4',discs:['#182728','#27947a','#f9d192']}
}
export type Theme=keyof typeof themes

export function applyTheme(name:Theme){
  const root=document.documentElement
  const theme=themes[name]
  root.style.setProperty('--accent',theme.accent)
  root.style.setProperty('--hero',theme.hero)
  root.style.setProperty('--peach',name==='peach'?'#f3c2ae':theme.hero)
  root.dataset.theme=name
}
