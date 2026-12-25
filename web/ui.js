import { lookupPlace } from './places.js'

const locale = location.hostname==='appassets.androidplatform.net' && !navigator.language.startsWith('de') ? 'en' : 'de'
let lang = localStorage.getItem('takt-lang') || locale

export const cities = {
  berlin: {id:'berlin', name:'Berlin', center:[52.5188,13.395]},
  hamburg: {id:'hamburg', name:'Hamburg', center:[53.551,9.992]},
  bremen: {id:'bremen', name:'Bremen', center:[53.078,8.809]},
  niedersachsen: {id:'niedersachsen', get name(){return tr('Niedersachsen','Lower Saxony')},
    center:[52.37649,9.74107], bounds:[[51.27,6.6],[53.94,11.67]]},
  koeln: {id:'koeln', get name(){return tr('Köln','Cologne')}, center:[50.9403,6.956]},
  dortmund: {id:'dortmund', name:'Dortmund', center:[51.5166,7.4639]},
  muenchen: {id:'muenchen', get name(){return tr('München','Munich')}, center:[48.1392,11.5669]}
}
// The long-distance network has a map view but no city pin.
export const networks = {
  ...cities,
  ice: {id:'ice', get name(){return tr('Deutschland','Germany')}, center:[51.1,10.45], bounds:[[47.25,5.85],[55.05,15.1]]}
}
const overview = {id:'all',center:[51.05,10.19],bounds:[[47.7,6.15],[54.1,14.22]]}
const picker = document.getElementById('city')
export let city,place
export function chooseCity(id,selected=null) {
  city=Object.hasOwn(networks,id)?networks[id]:overview
  place=city.id==='niedersachsen'?selected:null
  picker.value=city.id
  localStorage.setItem('takt-view',city.id)
  const url='?city='+city.id+(place?'&place='+place.slug:'')
  history.replaceState(null,'',url)
  document.getElementById('brand').href=url
}
const params=new URLSearchParams(location.search)
chooseCity(params.get('city') || localStorage.getItem('takt-view'),lookupPlace(params.get('place')))
window.addEventListener('pageshow',()=>{picker.value=city.id})

export function tr(de,en) {
  return lang === 'en' ? en : de
}

function initLanguage() {
  document.documentElement.lang = lang
  document.title = tr('Takt · Berlin, Hamburg, Bremen, Niedersachsen, Köln, Dortmund, München und ICE','Takt · Berlin, Hamburg, Bremen, Lower Saxony, Cologne, Dortmund, Munich and ICE')
  document.getElementById('map').setAttribute('aria-label',tr('Berlin, Hamburg, Bremen, Niedersachsen, Köln, Dortmund, München und das ICE-Netz','Berlin, Hamburg, Bremen, Lower Saxony, Cologne, Dortmund, Munich and the ICE network'))
  for (const element of document.querySelectorAll('[data-en]')) {
    const label = Array.from(element.childNodes).find(node => node.nodeType === Node.TEXT_NODE && node.textContent.trim())
    if (!label) continue
    element.dataset.de ??= label.textContent
    label.textContent = tr(element.dataset.de,element.dataset.en)
  }
  for (const element of document.querySelectorAll('[data-en-label]')) {
    element.dataset.deLabel ??= element.getAttribute('aria-label')
    element.setAttribute('aria-label',tr(element.dataset.deLabel,element.dataset.enLabel))
  }
  for (const element of document.querySelectorAll('[data-en-title]')) {
    element.dataset.deTitle ??= element.title
    element.title = tr(element.dataset.deTitle,element.dataset.enTitle)
  }
  const button = document.getElementById('lang')
  if (button) {
    button.textContent = tr('EN','DE')
    button.title = tr('Auf Englisch wechseln','Switch to German')
    button.setAttribute('aria-label',button.title)
    button.onclick=()=>{
      lang=tr('en','de')
      localStorage.setItem('takt-lang',lang)
      initLanguage()
      window.dispatchEvent(new Event('takt-language'))
    }
  }
}

initLanguage()

export const modes = {
  bus: {name: 'Bus', color:'#8250bb'},
  u: {name:'U-Bahn', color:'#1260c9'},
  s: {name:'S-Bahn', color:'#078447'},
  tram: {get name(){return tr('Tram / Stadtbahn','Tram / light rail')}, color:'#d72c49'},
  h: {get name(){return tr('H-Bahn','H-Bahn · Monorail')}, color:'#8e4a30'},
  ferry: {get name(){return tr('Fähre','Ferry')}, color:'#007e90'},
  rail: {get name(){return tr('Regionalbahn','Regional rail')}, color:'#cf590c'},
  ice: {get name(){return tr('ICE · Fernverkehr','ICE · High-speed rail')}, color:'#172e50'}
}

const paths = {
  star:'M12 2.5l2.95 6 6.62.97-4.8 4.68 1.14 6.6-5.91-3.12-5.91 3.12 1.14-6.6-4.8-4.68 6.62-.97z',
  h:'M2 3h20M8 3v5m8-5v5M5 8h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2zM3 15h18M9 8v7m6-7v7',
  ferry:'M4 17l-2-5 10-4 10 4-2 5M6 10V5h12v5M10 5V2h4v3m-2 3v9M2 20q2 2 5 0t5 0 5 0 5 0',
  up:'M6 15l6-6 6 6',
  right:'M9 6l6 6-6 6',
  close:'M6 6l12 12M6 18L18 6',
  back:'M20 12H4m7-7-7 7 7 7',
  plus:'M4 12h16M12 4v16',
  minus:'M4 12h16',
  search:'M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0zm-2 5.5 5 5',
  map:'M3 5l6-2 6 2 6-2v16l-6 2-6-2-6 2zM9 3v16m6-14v16',
  route:'M7 6a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0zM7 6h9.5a3 3 0 0 1 0 6h-9a3 3 0 0 0 0 6H21m-3.5-3.5L21 18l-3.5 3.5',
  info:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0zM11 11h1v5m-1 0h2m-1-9v.25',
  expand:'M9 4H4v5m11-5h5v5M4 15v5h5m6 0h5v-5',
  center:'M20 12a8 8 0 1 1-16 0 8 8 0 1 1 16 0zM12 1v4m0 14v4M1 12h4m14 0h4m-9 0a2 2 0 1 1-4 0 2 2 0 1 1 4 0',
  pin:'M20 10c0 5-8 12-8 12s-8-7-8-12a8 8 0 1 1 16 0zM15 10a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
  stop:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0zM8.5 7v10M15.5 7v10m-7-5h7',
  bus:'M5 18V6q0-3 3-3h8q3 0 3 3v12q0 1-1 1H6q-1 0-1-1zM5 7h14M5 13h14M7 19v2m10-2v2M8 16h1m6 0h1M2 9v3m20-3v3',
  tram:'M5 16V9q0-3 3-3h8q3 0 3 3v7q0 2-2 2H7q-2 0-2-2zM5 12h14M8 15h1m6 0h1M9 18l-3 4m9-4 3 4M9 2h7l-4 4',
  rail:'M5 15l1-8q.4-4 6-4t6 4l1 8q0 3-3 3H8q-3 0-3-3zM6 10h12M9 14h.4m5.2 0h.4M9 18l-4 4m10-4 4 4M8 21h8',
  walk:'M16 4a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0zM6 12l2-4 5-1 3 4 4 1m-7-5-2 7 4 3 1 5m-6-8-2 5-4 2',
  swap:'M7 20V4m-4 4 4-4 4 4m6-4v16m4-4-4 4-4-4',
  clock:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0zM12 6v6l4 2',
  arrow:'M4 12h16m-6-6 6 6-6 6',
  layers:'M3 7l9-4 9 4-9 4zM3 12l9 4 9-4M3 17l9 4 9-4'
}
export function icon(name){
  return `<svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[name]}"/></svg>`
}
export function modeIcon(key) {
  const shape = ['u','s','ice'].includes(key) ? key.toUpperCase() : icon(key)
  return `<span class="modeIcon ${key}" style="background:${modes[key].color}">${shape}</span>`
}
export const $ = id => document.getElementById(id)
export function esc(s){
  const el=document.createElement('span')
  el.textContent=s
  return el.innerHTML.replaceAll('"','&quot;')
}
export function badge(v) {
  return `<b class="badge" style="background:${modes[v.Mode].color}">${esc(v.Line)}</b>`
}
export const now=()=>Date.now()/1000
const shortTime=new Intl.DateTimeFormat(tr('de-DE','en-GB'),{hour:'2-digit',minute:'2-digit',timeZone:'Europe/Berlin'})
const fullTime=new Intl.DateTimeFormat(tr('de-DE','en-GB'),{hour:'2-digit',minute:'2-digit',second:'2-digit',timeZone:'Europe/Berlin'})
export const clock=(sec,full=false)=>(full?fullTime:shortTime).format(sec*1000)
export function delay(stop) {
  if(!stop.Live) return tr('Fahrplan','Scheduled')
  const min=Math.round(stop.Delay/60)
  return min ? (min>0?'+':'')+min+' min' : tr('Pünktlich','On time')
}
export function prediction(stop) {
  const color=stop.Live ? (stop.Delay>=30?'late':'onTime') : 'muted'
  return `<span class="${color}">${delay(stop)}</span>`
}
export function duration(a,b) {return Math.max(1,Math.round((b-a)/60))+' min'}

