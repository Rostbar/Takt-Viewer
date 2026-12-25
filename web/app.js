import { $, tr, now, clock, prediction, esc, modes, icon, modeIcon, badge, duration, city, networks, chooseCity, place } from './ui.js'
import { normalize, matchPlaces, nearbyStops, nearTown } from './places.js'
import { initMap, updateMap, position, focusCity, updatePins } from './map.js'
import { favoritesKey, loadFavorites, saveFavorites, resolveFavorites } from './favorites.js'

const panel=$('panel')
const content=$('content')
const keys=Object.keys(modes)
const cityFilters=new Set(keys)
const filtersForView=()=>city.id==='ice'?new Set(['ice']):cityFilters
let filters=filtersForView()
const mobile=()=>window.innerWidth<=720
const stationName=id=>esc(stations[id].Name)
const modeName=key=>modes[key].name
const iceOnly=()=>filters.size===1 && filters.has('ice')
const iceBoard=id=>iceOnly() && stations[id].Modes.includes('ice')
const onRoute=()=>page==='plan'||page==='results'
const regionNames=Object.values(networks)
const rideRegion=v=>v.ID.split('/',1)[0]
function regionLabel(v){
  if(v.slug){
    const near=nearTown(v)
    return tr('Ort · ','Place · ')+(near?tr('bei ','near ')+near:networks.niedersachsen.name)
  }
  const network=networks[v.Region||rideRegion(v)]?.name||''
  if(v.Taxi?.Only) return tr('Nur Anruf-Sammel-Taxi','Shared taxi only')
  return v.InLowerSaxony?networks.niedersachsen.name+' · '+tr('Netz '+network,network+' network'):network
}
const lineLabel=v=>v.Mode==='ice'?esc(v.Line):modeName(v.Mode)+' '+esc(v.Line)
function syncStatus(){
  if(!lastSuccess || now()-lastSuccess>60) return
  const visible=iceOnly()?[networks.ice]:regionNames
  const ready=visible.filter(a=>feeds[a.id]).length
  const live=visible.some(a=>feeds[a.id]?.Updated)
  $('signal').textContent=ready<visible.length?tr('Netze ','Networks ')+ready+'/'+visible.length:
    live?'Live':tr('Fahrplan','Timetable')
  $('status').classList.toggle('online',live)
}
let feeds={}
let page='all', selection=null, selectedLine=null, showStops=true, stations=[], vehicles=[]
let lastSuccess=0, version='', requestID=0, noticeTimer, trips=[], selectedTrip=0
let origin=null,destination=null,departure=''
let searchIndex=[]
let favorites=loadFavorites(),favoriteIDs=[],fromFavorites=false
const count=n=>n.toLocaleString(tr('de-DE','en-GB'))
const titleRow=(text,action='back',end='')=>`<div class="titleRow"><button class="plain" id="back" aria-label="${tr('Zurück','Back')}">${icon(action)}</button><h2>${text}</h2>${end}</div>`
const queryInput=(id,placeholder,value='')=>`<div class="entry"><div class="field">${icon(id==='search'?'search':id==='start'?'center':'pin')}<input id="${id}" autocomplete="off" placeholder="${placeholder}" aria-label="${placeholder}" value="${esc(value)}"><button class="clear plain" aria-label="${tr('Löschen','Clear')}" type="button">${icon('close')}</button></div><div class="suggestions" hidden></div></div>`

for(const el of document.querySelectorAll('[data-icon]')) el.innerHTML=icon(el.dataset.icon)
function notice(msg) {
  clearTimeout(noticeTimer)
  $('notice').textContent=msg
  $('notice').hidden=false
  noticeTimer=setTimeout(()=>$('notice').hidden=true,5000)
}

async function api(path) {
  const url=new URL('/api/'+path,location.origin)
  url.searchParams.set('city','all')
  if(version && !['stations','live'].includes(path)) url.searchParams.set('version',version)
  const res=await fetch(url,{signal:AbortSignal.timeout(18000)})
  if(!res.ok){
    const err=new Error(String(res.status))
    err.status=res.status
    throw err
  }
  return res.json()
}

function update(focus=false){
  let mode=page, list=vehicles, route=[]
  if(page==='favorites') mode='all'
  if(page==='ride') list=selection?[selection]:[]
  if(page==='plan') {
    selection={from:origin,to:destination}
    list=[]
  }
  if(page==='line') list=lineRides()
  if(page==='results'){
    mode='plan'
    list=[]
    route=trips[selectedTrip].map(l=>({journey:l.Lines,from:l.From,to:l.To,
      points:l.Lines?.Path||[stations[l.From].Point,stations[l.To].Point]}))
  }
  updateMap({mode,selection,filters,showStops,stations,vehicles:list,route},focus)
}

function compact(flag){
  panel.classList.toggle('collapsed',flag)
  $('collapse').setAttribute('aria-label',flag?tr('Öffnen','Expand panel'):tr('Verkleinern','Collapse panel'))
}
function enter(next,value=null){
  page=next
  selection=value
  requestID++
  panel.dataset.page=page
  $('legend').hidden=page==='results'
  content.scrollTop=0
  compact(false)
  $('homeTab').classList.toggle('active',!onRoute())
  $('planTab').classList.toggle('active',onRoute())
  $('central').title=$('central').ariaLabel=page==='all'?tr('Zurück zur Kartenansicht','Reset map view'):tr('Ansicht zentrieren','Recenter view')
  return requestID
}

function home(focus=false){
  if(!stations.length) return
  enter('all')
  selectedLine=null
  content.innerHTML=`
    <div class="homeSearch">
      ${queryInput('search',tr('Ort, Linie oder Haltestelle','Find a place, line or stop'))}
      ${starButton('favorites',tr('Favoriten','Favorites'))}
    </div>
    ${place?'<section id="nearby"></section>':''}
    <section class="filterList">
      <div class="groupTitle"><h3>${tr('Verkehrsmittel','Transport modes')}</h3><button class="link" id="toggleAll"></button></div>
      ${keys.map(k=>`<button class="filter" role="switch" id="mode-${k}">${modeIcon(k)} <span>${modeName(k)}</span><b id="count-${k}"></b><i class="toggle"></i></button>`).join('')}
      <button class="filter stations" id="stops" role="switch"><i class="stopIcon">${icon('stop')}</i><span>${tr('Haltestellen','Stops')}</span><i class="toggle"></i></button>
    </section>
    <button class="footnote" id="details">${icon('info')}<span id="total"></span>${icon('right')}</button>`
  if(place) showNearby()
  search('search',id=>showStation(id),true)
  $('favorites').onclick=showFavorites
  syncFavoriteStar()
  $('toggleAll').onclick=()=>{
    if(filters.size===keys.length) filters.clear()
    else keys.forEach(k=>filters.add(k))
    syncFilters()
  }
  keys.forEach(k=>$('mode-'+k).onclick=()=>{
    if(filters.has(k)) filters.delete(k)
    else filters.add(k)
    syncFilters()
  })
  $('stops').onclick=()=>{
    showStops=!showStops
    syncFilters()
  }
  $('details').onclick=showInfo
  syncFilters()
  update(focus)
}
function taxiLink(){
  return `<a class="astLink" href="https://kvg-bus.de/cuxhaven/mobilitaet/anruf-sammel-taxi-ast/" target="_blank" rel="noopener">${tr('Anruf-Sammel-Taxi · Anmeldung bei der KVG','Shared taxi · Book with KVG')}${icon('right')}</a>`
}
function showNearby(){
  const stops=nearbyStops(place.Point,stations)
  const distance=meters=>meters<1000?Math.round(meters)+' m':count(Math.round(meters/100)/10)+' km'
  const reset=tr('Zurück zur Landesansicht','Back to state overview')
  $('nearby').innerHTML=`<div class="titleRow"><h2>${esc(place.Name)}</h2>
      <button class="plain" id="closePlace" title="${reset}" aria-label="${reset}">${icon('close')}</button></div>
    <small>${tr('Haltestellen · Luftlinie vom Ortskern','Stops · Straight-line distance from centre')}</small>
    ${stops.map(({id,meters},i)=>`<button class="nearStop" ${i>=3?'hidden':''}>
      ${icon('pin')}<span>${stationName(id)}${stations[id].Taxi?.Only?'<small>'+tr('Nur Anruf-Sammel-Taxi','Shared taxi only')+'</small>':''}</span><small>${distance(meters)}</small>${icon('right')}
    </button>`).join('')}
    ${stops.length>3?'<button class="link" id="moreStops" aria-expanded="false">'+tr('Mehr Haltestellen','More stops')+'</button>':''}
    ${stops.some(({id})=>stations[id].Taxi)?taxiLink():''}
    ${!stops.length?'<p class="hint">'+tr('Keine Haltestellen im Umkreis von 5 km geladen.','No stops loaded within 5 km.')+'</p>':''}`
  $('closePlace').onclick=()=>jump('niedersachsen')
  const rows=Array.from($('nearby').querySelectorAll('.nearStop'))
  rows.forEach((b,i)=>b.onclick=()=>showStation(stops[i].id))
  const more=$('moreStops')
  if(more) more.onclick=()=>{
    const expand=more.getAttribute('aria-expanded')==='false'
    more.setAttribute('aria-expanded',expand)
    more.textContent=expand?tr('Weniger anzeigen','Show less'):tr('Mehr Haltestellen','More stops')
    rows.slice(3).forEach(b=>b.hidden=!expand)
  }
}

function running(){
  const time=now()
  return vehicles.filter(v=>v.Start<=time && time<v.Stops.at(-1).Arr)
}
function syncFilters(){
  $('toggleAll').textContent=filters.size===keys.length?tr('Alle aus','Hide all'):tr('Alle an','Show all')
  for(const key of keys) $('mode-'+key).setAttribute('aria-checked',filters.has(key))
  $('stops').setAttribute('aria-checked',showStops)
  counts()
  syncStatus()
  update()
}
function counts(){
  const live=running()
  for(const key of keys) $('count-'+key).textContent=count(live.filter(v=>v.Mode===key).length)
  const n=live.filter(v=>filters.has(v.Mode)).length
  $('total').textContent=count(n)+' '+tr('Fahrten gesamt · Positionen geschätzt','trips in total · Estimated positions')
}

function starButton(id,label,extra=''){
  return `<button type="button" class="star" id="${id}" title="${label}" aria-label="${label}" ${extra}>${icon('star')}</button>`
}
function syncFavoriteStar(){
  if(page==='all'){
    $('favorites').classList.toggle('saved',favorites.length>0)
  }else if(page==='station'){
    const saved=favoriteIDs.includes(selection)
    const button=$('favorite')
    const label=saved?tr('Aus Favoriten entfernen','Remove from favorites'):tr('Zu Favoriten hinzufügen','Add to favorites')
    button.title=label
    button.setAttribute('aria-label',label)
    button.setAttribute('aria-pressed',saved)
  }
}
function changeFavorites(next){
  if(!saveFavorites(next)){
    notice(tr('Favoriten konnten nicht gespeichert werden.','Unable to save favorites.'))
    return
  }
  notice(next.length>favorites.length?tr('Zu Favoriten hinzugefügt','Added to favorites'):tr('Aus Favoriten entfernt','Removed from favorites'))
  reloadFavorites()
}
function reloadFavorites(){
  favorites=loadFavorites()
  favoriteIDs=resolveFavorites(favorites,stations)
  if(page==='favorites') showFavorites()
  else if(stations.length) syncFavoriteStar()
}
window.addEventListener('storage',e=>{
  if(e.key===favoritesKey || e.key===null) reloadFavorites()
})
function showFavorites(){
  enter('favorites')
  content.innerHTML=titleRow(tr('Favoriten','Favorites'))+
    (favorites.length?`<div class="favoriteList">${favorites.map((saved,i)=>{
      const id=favoriteIDs[i], stop=stations[id]||saved
      const area=regionLabel(stop)
      const status=id===null?tr('Derzeit nicht verfügbar','Currently unavailable'):''
      const label=tr('Aus Favoriten entfernen','Remove from favorites')+' · '+esc(stop.Name)
      return `<div class="favoriteRow">
        <button class="openStop" ${id===null?'disabled':''}>
          ${icon('pin')}<span>${esc(stop.Name)}<small>${esc([area,status].filter(Boolean).join(' · '))}</small></span>${icon('right')}
        </button>
        ${starButton('remove-'+i,label,'aria-pressed="true"')}
      </div>`
    }).join('')}</div>`:
    `<p class="message">${tr('Öffne eine Haltestelle und tippe auf den Stern, um sie hier zu speichern.','Open a stop and tap the star to save it here.')}</p>`)
  $('back').onclick=()=>{home();$('favorites').focus()}
  content.querySelectorAll('.openStop').forEach((button,i)=>{
    button.onclick=()=>showStation(favoriteIDs[i])
    $('remove-'+i).onclick=()=>changeFavorites(favorites.filter((_,index)=>index!==i))
  })
  update()
}

function search(inputId,choose,includeLines=false){
  const field=$(inputId), wrap=field.closest('.entry')
  const box=wrap.querySelector('.suggestions')
  const clear=wrap.querySelector('.clear')
  let marked=0,items=[]
  const render=()=>{
    const q=normalize(field.value)
    marked=0
    if(!q){
      items=favoriteIDs.filter(id=>id!==null).map(id=>searchIndex[id])
      box.hidden=!items.length
      renderItems()
      return
    }
    box.hidden=false
    const lines=new Map()
    if(includeLines) for(const v of running()) {
      const line=normalize(v.Line)
      if(line.startsWith(q) || (v.Mode==='h' && line.replace(/^hb/,'hbahn').startsWith(q))){
        lines.set(rideRegion(v)+'/'+v.Mode+'/'+v.Line,v)
      }
    }
    const score=s=>{
      const local=city.id==='ice'?s.Modes.includes('ice'):s.Region===city.id || (city.id==='niedersachsen' && s.InLowerSaxony)
      const match=s.names.includes(q)?1000:s.names[0].startsWith(q)?400:0
      return match+(local?100:0)+s.Modes.length*25-s.names[0].length-(s.Taxi?.Only?80:0)
    }
    // Score each stop once even for broad searches across a whole state.
    const matches=searchIndex.filter(s=>s.names.some(name=>name.includes(q)))
      .map(stop=>({stop,rank:score(stop)})).sort((a,b)=>b.rank-a.rank).slice(0,9).map(m=>m.stop)
    const lineItems=Array.from(lines.values()).sort((a,b)=>a.Line.length-b.Line.length||Number(rideRegion(b)===city.id)-Number(rideRegion(a)===city.id)||a.Line.localeCompare(b.Line))
    // The planner needs an actual boarding stop, never a settlement centre.
    const towns=includeLines?matchPlaces(q):[]
    const first=matches[0]
    const exactPlace=towns.some(p=>p.key===q || p.alias===q)
    const localStop=first && first.Region===city.id && city.id!=='niedersachsen'
    const stopFirst=first && (exactPlace?localStop && first.names.includes(q):localStop || first.names.includes(q))
    matches.splice(stopFirst?1:0,0,...towns)
    items=[...lineItems.slice(0,4),...matches]
    renderItems()
  }
  function renderItems(){
    box.innerHTML=items.map((s,i)=>`<button type="button" class="suggest ${i===0?'marked':''} ${favoriteIDs.includes(s.id)?'savedStop':''}">
      ${s.slug?icon('map'):s.Line?badge(s):favoriteIDs.includes(s.id)?icon('star'):icon('pin')}<span>${s.Mode==='ice'?tr('Fernverkehr','High-speed rail'):s.Line?lineLabel(s):esc(s.Name)}<small>${esc(regionLabel(s))}</small></span>
      ${s.Modes?s.Modes.map(k=>`<i style="background:${modes[k].color}"></i>`).join(''):icon('right')}</button>`).join('')||
      `<p class="message">${tr('Keine Treffer','No matches')}</p>`
    Array.from(box.querySelectorAll('button')).forEach((el,i)=>el.onclick=()=>pick(i))
  }
  function pick(i){
    const s=items[i]
    if(!s) return
    box.hidden=true
    field.value=s.Name||s.Line
    if(s.slug) jump('niedersachsen',s)
    else if(s.Line) showLine(s)
    else choose(s.id)
    field.blur()
  }
  field.onfocus=()=>{field.select();render()}
  field.oninput=()=>{if(!includeLines) choose(null);render()}
  clear.onclick=()=>{
    field.value=''
    if(!includeLines) choose(null)
    field.focus()
    render()
  }
  wrap.onfocusout=e=>{if(!wrap.contains(e.relatedTarget)) box.hidden=true}
  field.onkeydown=e=>{
    if(e.key==='Escape'){box.hidden=true;field.blur();e.stopPropagation()}
    if(box.hidden || !items.length) return
    if(e.key==='Enter'){e.preventDefault();pick(marked)}
    if(e.key==='ArrowDown'||e.key==='ArrowUp'){
      e.preventDefault()
      box.children[marked].classList.remove('marked')
      marked=(marked+(e.key==='ArrowDown'?1:-1)+items.length)%items.length
      box.children[marked].classList.add('marked')
      box.children[marked].scrollIntoView({block:'nearest'})
    }
  }
}

function lineRides(){
  return running().filter(v=>v.Mode===selectedLine.Mode && v.Line===selectedLine.Line && rideRegion(v)===rideRegion(selectedLine))
}
function showLine(v){
  enter('line')
  selectedLine=v
  content.innerHTML=titleRow(lineLabel(v)+' · '+regionLabel(v))+'<div id="rows"></div>'
  $('back').onclick=()=>home(true)
  lineRows()
  update(true)
}
function lineRows(){
  const list=lineRides()
  $('rows').innerHTML=list.map(v=>{
    const pos=position(v,now())
    if(!pos) return ''
    return `<button class="departure" data-ride="${esc(v.ID)}">${badge(v)}<span>${esc(v.Head)}<small>${stationName(pos.next.Station)}</small></span><b>${clock(pos.next.Arr)}<small>${prediction(pos.next)}</small></b></button>`
  }).join('')||`<p class="message">${tr('Keine laufenden Fahrten','No active trips')}</p>`
  bindRides()
}
function bindRides(){
  content.querySelectorAll('[data-ride]').forEach(b=>b.onclick=()=>showRide(b.dataset.ride))
}

async function showStation(id,focus=true){
  if(page!=='station') fromFavorites=page==='favorites'
  const token=enter('station',id)
  selectedLine=null
  const taxi=stations[id].Taxi
  content.innerHTML=titleRow(stationName(id),'back',starButton('favorite',''))+`<div class="actions"><button id="asFrom">${icon('center')}${tr('Als Start','Start here')}</button><button id="asTo">${icon('pin')}${tr('Als Ziel','End here')}</button></div>
    ${taxi?`<div class="taxiInfo"><strong>AST ${esc(taxi.Lines.join(', '))}</strong><small>${taxi.Only?tr('Hier halten nur Sammeltaxis mit Voranmeldung.','Only pre-booked shared taxis serve this stop.'):tr('Nur nach Voranmeldung. Im Routenplaner nicht enthalten.','Advance booking required. Excluded from route planning.')}</small>${taxiLink()}</div>`:''}
    <h3 class="sub" ${taxi?.Only?'hidden':''}>${iceBoard(id)?tr('ICE-Abfahrten','ICE departures'):tr('Nächste Abfahrten','Next departures')}</h3><div id="rows"><p class="message">…</p></div>`
  $('back').onclick=()=>fromFavorites?showFavorites():home(!!place)
  syncFavoriteStar()
  $('favorite').onclick=()=>changeFavorites(favoriteIDs.includes(id)?
    favorites.filter((_,i)=>favoriteIDs[i]!==id):[stations[id],...favorites])
  $('asFrom').onclick=()=>{origin=id;if(destination===id)destination=null;planner()}
  $('asTo').onclick=()=>{destination=id;if(origin===id)origin=null;planner()}
  update(focus)
  await refreshStation(token,id)
}
const dayFormat=locale=>new Intl.DateTimeFormat(locale,{
  weekday:'long',day:'numeric',month:'long',timeZone:'Europe/Berlin'
})
const dates={de:dayFormat('de-DE'),en:dayFormat('en-GB')}
const serviceDate=sec=>dates[tr('de','en')].format(sec*1000)
async function refreshStation(token,id){
  if(stations[id].Taxi?.Only){
    $('rows').hidden=true
    return
  }
  try{
    const deps=await api('departures?later=1&station='+id+(iceBoard(id)?'&mode=ice':''))
    if(token!==requestID) return
    let day=serviceDate(now())
    $('rows').innerHTML=deps.map(d=>{
      const date=serviceDate(d.Dep)
      const heading=date===day?'':'<h3 class="boardDay">'+date+'</h3>'
      day=date
      return heading+`<button class="departure" data-ride="${esc(d.ID)}">${badge(d)}<span>${esc(d.Head)}</span><b>${clock(d.Dep)}<small>${prediction(d)}</small></b></button>`
    }).join('')||
      `<p class="message">${tr('Keine Abfahrten in den nächsten sieben Tagen gefunden.','No departures found in the next seven days.')}</p>`
    bindRides()
  }catch{if(token===requestID) $('rows').textContent=tr('Abfahrten nicht verfügbar.','Departures unavailable.')}
}

async function showRide(id){
  const token=enter('ride')
  content.innerHTML=`<p class="message">${tr('Fahrt wird geladen …','Loading trip …')}</p>`
  update()
  await refreshRide(token,id,true)
}
async function refreshRide(token,id,focus=false){
  try{
    const v=await api('ride?id='+encodeURIComponent(id))
    if(token!==requestID) return
    selection=v
    const scroll=content.scrollTop
    content.innerHTML=titleRow(`${badge(v)} ${esc(v.Head)}`,'close')+
      `<div class="next" id="next"></div>
      <div class="groupTitle"><h3>${tr('Fahrtverlauf','Trip stops')}</h3><span>${v.Stops.length} ${tr('Halte','stops')}</span></div>
      <div class="timeline" style="--line:${modes[v.Mode].color}">
      ${v.Stops.map((s,i)=>`<button class="call" title="${tr('Abfahrten anzeigen','Show departures')}" data-i="${i}">
        <time>${clock(i===v.Stops.length-1?s.Arr:s.Dep)}</time><i></i><span>${stationName(s.Station)}</span><small>${prediction(s)}</small></button>`).join('')}</div>`
    $('back').onclick=()=>selectedLine?showLine(selectedLine):home(true)
    content.querySelectorAll('.call').forEach(el=>el.onclick=()=>showStation(v.Stops[el.dataset.i].Station))
    rideProgress()
    content.scrollTop=scroll
    update(focus)
  }catch(e){
    if(token!==requestID) return
    if(!focus && e.status!==404) return
    home(true)
    notice(tr('Fahrt entfällt oder ist nicht verfügbar.','Trip cancelled or unavailable.'))
  }
}
function rideProgress(){
  const v=selection
  const p=position(v,now())
  const pending=now()<v.Stops[0].Dep
  const current=p?(p.waiting?p.i-1:p.i):pending?0:v.Stops.length-1
  const s=v.Stops[current]
  const label=p?(p.waiting?tr('Am Halt','At stop'):tr('Nächster Halt','Next stop')):pending?tr('Abfahrt','Departure'):tr('Angekommen','Arrived')
  const future=pending && serviceDate(s.Dep)!==serviceDate(now())?' · '+serviceDate(s.Dep):''
  const straight=v.Mode==='ice' && p && !p.waiting && s.Index-v.Stops[current-1].Index===1
  const estimate=straight?tr('Luftlinie · geschätzt','Straight-line estimate'):tr('Position geschätzt','Estimated position')
  $('next').innerHTML=`<small>${label}${future}</small><div><strong>${stationName(s.Station)}</strong><b>${clock(p?.waiting||pending?s.Dep:s.Arr)}</b></div><small>${prediction(s)} · ${estimate}</small>`
  content.querySelectorAll('.call').forEach((el,i)=>{
    el.classList.toggle('past',i<current)
    el.classList.toggle('current',i===current)
  })
}

function planner(){
  if(!stations.length) return
  enter('plan')
  selectedLine=null
  content.innerHTML=`<form id="planner">
    <div class="endpoints"><div>
      ${queryInput('start',tr('Start wählen','Choose origin'),stations[origin]?.Name)}
      ${queryInput('end',tr('Ziel wählen','Choose destination'),stations[destination]?.Name)}
    </div><button id="swap" class="plain" type="button" title="${tr('Start und Ziel tauschen','Swap stops')}">${icon('swap')}</button></div>
    <div class="when"><label for="time">${icon('clock')}${tr('Abfahrt','Depart')}</label>
    <button type="button" class="link" id="now">${tr('Jetzt','Now')}</button></div>
    <input id="time" type="datetime-local" value="${departure}">
    <button class="primary" type="submit">${tr('Verbindung suchen','Find routes')}${icon('arrow')}</button>
    <p class="hint" id="hint">${tr('Wähle die Haltestellen über die Suche oder auf der Karte.','Choose stops using the search fields or the map.')}</p>
    </form>`
  search('start',id=>{origin=id;update()})
  search('end',id=>{destination=id;update()})
  $('swap').onclick=()=>{[origin,destination]=[destination,origin];planner()}
  $('time').oninput=e=>{departure=e.target.value}
  $('now').onclick=()=>{departure='';setTime()}
  if(!departure) setTime()
  $('planner').onsubmit=async e=>{
    e.preventDefault()
    if(origin===null||destination===null||origin===destination){
      $('hint').textContent=tr('Wähle zwei verschiedene Haltestellen aus den Vorschlägen.','Select two different stops from the suggestions.')
      return
    }
    const token=++requestID
    $('hint').textContent=tr('Suche läuft …','Searching …')
    try{
      const data=await api(`plan?from=${origin}&to=${destination}&at=${encodeURIComponent(departure)}`)
      if(token!==requestID) return
      if(!data.length){
        $('hint').textContent=tr('Keine Verbindung im Suchzeitraum. Versuche eine andere Abfahrtszeit.','No connection found. Try a different departure time.')
        return
      }
      trips=data
      results(0)
    } catch {if(token===requestID) $('hint').textContent=tr('Suche fehlgeschlagen. Bitte erneut versuchen.','Search failed. Please try again.')}
  }
  update()
}
function setTime(){
  const berlinTime=new Intl.DateTimeFormat('sv-SE',{dateStyle:'short',timeStyle:'short',timeZone:'Europe/Berlin'})
  $('time').value=berlinTime.format(new Date()).replace(' ','T')
}
function results(index){
  enter('results')
  selectedTrip=index
  const path=trips[index]
  content.innerHTML=titleRow(tr('Verbindungen','Journeys'))+
    `<div class="choices">${trips.map((legs,i)=>`<button class="choice ${i===index?'chosen':''}" data-index="${i}">
    <div><strong>${clock(legs[0].Dep)} → ${clock(legs.at(-1).Arr)}</strong><b>${duration(legs[0].Dep,legs.at(-1).Arr)}</b></div>
    <div class="steps">${legs.map(l=>l.Lines?badge(l.Lines):icon('walk')).join(icon('right'))}</div></button>`).join('')}</div>
    <h3 class="sub">${tr('Deine Route','Your route')}</h3>
    ${path.map(l=>`<div class="part">
      <b>${l.Lines?badge(l.Lines):icon('walk')}</b>
      <span><strong>${l.Lines?esc(l.Lines.Head):tr('Zu Fuß · geschätzt','Walk · estimated')}</strong>
      <small>${clock(l.Dep)} &nbsp; ${stationName(l.From)}</small>
      <small>${clock(l.Arr)} &nbsp; ${stationName(l.To)}</small>
      <small>${duration(l.Dep,l.Arr)} ${l.Lines?' · '+prediction(l.Lines.Stops[0]):''}</small></span>
    </div>`).join('')}`
  $('back').onclick=planner
  content.querySelectorAll('.choice').forEach(b=>b.onclick=()=>results(Number(b.dataset.index)))
  update(true)
}

function clickMap(item){
  if(page==='plan' && !item.ride) {
    if(origin===null || destination!==null){origin=item.id;destination=null}
    else destination=item.id
    planner()
    return
  }
  if(item.ride) {
    if(page!=='ride') showRide(item.ride.ID)
  } else showStation(item.id)
}

function showInfo(){
  if(location.hostname==='appassets.androidplatform.net'){
    $('phoneData').hidden=false
    $('phoneData').querySelector('a').href='/timetables?lang='+document.documentElement.lang
  }
  const active=running()
  $('summary').innerHTML=regionNames.map(area=>{
    const f=feeds[area.id]
    const list=active.filter(v=>rideRegion(v)===area.id)
    const n=list.filter(v=>position(v,now())?.next.Live).length
    const title='<strong>'+(area.id==='ice'?'ICE · ':'')+area.name+'</strong>'
    if(!f) return title+'<small>'+tr('Fahrplan wird geladen …','Loading timetable …')+'</small>'
    const stamp=f.Updated?clock(f.Updated,true):'–'
    const status=tr(
      count(n)+' von '+count(list.length)+' Fahrten mit Prognose',
      count(n)+' of '+count(list.length)+' trips with predictions')
    const versionLabel=['muenchen','dortmund'].includes(area.id)?tr(' · Abruf ',' · Retrieved '):tr(' · Datenstand ',' · Timetable data ')
    return title+' · '+status+'<small>'+tr('Echtzeit ','Feed ')+stamp+versionLabel+esc(f.Version)+'</small>'
  }).join('')
  if(!$('about').open) $('about').showModal()
}
function jump(id,selected=null){
  chooseCity(id,selected)
  // Keep the user's local filters intact while exploring the ICE network.
  filters=filtersForView()
  if(page!=='plan') home()
  else update()
  syncStatus()
  if(mobile()) compact(true)
  focusCity()
}
$('city').onchange=e=>jump(e.target.value)
$('about').querySelector('button').onclick=()=>$('about').close()
$('info').onclick=showInfo
$('status').onclick=showInfo
$('brand').onclick=e=>{e.preventDefault();if(page==='plan') home();jump('all')}
$('homeTab').onclick=()=>home(onRoute()||page==='ride'||page==='line')
$('planTab').onclick=planner
$('collapse').onclick=()=>compact(!panel.classList.contains('collapsed'))
window.addEventListener('takt-language',()=>{
  const collapsed=panel.classList.contains('collapsed')
  const scroll=content.scrollTop
  if(page==='plan') planner()
  else if(page==='results') results(selectedTrip)
  else if(page==='line') showLine(selectedLine)
  else if(page==='station') showStation(selection,false)
  else if(page==='ride' && selection) refreshRide(++requestID,selection.ID)
  else if(page==='favorites') showFavorites()
  else if(page==='all') home()
  compact(collapsed)
  content.scrollTop=scroll
  syncStatus()
})
function back(){
  if($('about').open) $('about').close()
  else if(page==='results') planner()
  else if(page==='ride' && selectedLine) showLine(selectedLine)
  else if(page==='station' && fromFavorites) showFavorites()
  else if(page!=='all') home((page!=='station' || !!place) && page!=='favorites')
  else if(mobile() && !panel.classList.contains('collapsed')) compact(true)
  else if(place) jump('niedersachsen')
  else if(city.id!=='all') jump('all')
  else return false
  return true
}
window.taktBack=back
document.addEventListener('keydown',e=>{
  if(e.key==='Escape' && !$('about').open) back()
})
function tick(){
  $('clock').textContent=clock(now(),true)
  if(page==='ride' && selection) rideProgress()
  if(page==='plan' && !departure && document.activeElement!==$('time')) setTime()
  if(page==='all' && $('total')) counts()
  const totals=Object.fromEntries(regionNames.map(area=>[area.id,0]))
  for(const ride of running()) if(filters.has(ride.Mode)) totals[rideRegion(ride)]++
  updatePins(totals,feeds)
}
async function poll(remainingFastPolls=5){
  try{
    const data=await api('live')
    if(!stations.length || data.Version!==version) {
      // A late region can change stop indices. Never mix two snapshots.
      const current=await api('stations')
      if(current.Version!==data.Version){setTimeout(poll,250);return}
      const first=!stations.length
      const collapsed=panel.classList.contains('collapsed')
      version=current.Version
      stations=current.Stations
      favoriteIDs=resolveFavorites(favorites,stations)
      origin=destination=null
      trips=[]
      const stateAliases=[['Hannover','Hanover'],['Braunschweig','Brunswick']]
      const cityAliases=[['Köln','Koeln','Cologne'],['München','Muenchen','Munich']]
      searchIndex=stations.map((s,id)=>{
        const full=s.Name.replace(/^(S\+U|U|S) /,'')
        const name=full.replace(/^(Hamburg|Bremen|Berlin|Köln|München|Dortmund|Hannover|Braunschweig)[-, ]+/,'')
        const short=full.replace(/\(Oldb\)/gi,'')
        const names=[name,s.Name,name.replace(/\(Oldb\)/gi,'').replace(/Hbf\b/i,'Hauptbahnhof'),
          short.replace(/Hbf\b/i,'Hauptbahnhof'),short.replace(/Hauptbahnhof/i,'Hbf')]
        // Most MVV stop names omit the city, e.g. "Marienplatz".
        const qualified=s.Region==='muenchen' && !full.includes('München')?'München '+full:full
        if(qualified!==full) names.push(qualified)
        for(const [cityName,ascii,english] of cityAliases){
          if(!qualified.includes(cityName)) continue
          for(const prefix of [ascii,english]){
            const alias=qualified.replace(cityName,prefix)
            names.push(alias)
            if(/Hbf\b/i.test(alias)) names.push(alias.replace(/Hbf\b/i,'Hauptbahnhof'))
          }
          if(full===cityName+' Hbf') names.push(english+' central station',english+' main station')
        }
        for(const [local,english] of stateAliases){
          if(!full.startsWith(local)) continue
          names.push(full.replace(local,english))
          if(/^(Hbf|Hauptbahnhof)$/.test(name)){
            names.push(english+' Hbf',english+' Hauptbahnhof',english+' main station',english+' central station',
              local+' main station',local+' central station')
          }
        }
        if(full.startsWith('Dortmund')) names.push('DO '+name)
        if(full==='Dortmund Hbf') names.push('Dortmund main station','Dortmund central station')
        if(full==='Dortmund Airport/Terminal') names.push('Dortmund Airport','Dortmund Flughafen','Flughafen Dortmund','DTM')
        if(full==='Dortmund Signal-Iduna-Park') names.push('Westfalenstadion','Dortmund Westfalenstadion')
        if(full==='Dortmund Universität S') names.push('Dortmund University','TU Dortmund')
        if(full==='München Ost') names.push('Ostbahnhof','München Ostbahnhof','Muenchen Ostbahnhof','Munich Ostbahnhof','Munich East')
        if(full==='Flughafen München') names.push('München Flughafen','Muenchen Flughafen','Munich Airport','MUC')
        return {...s,id,names:[...new Set(names.map(normalize))]}
      })
      if(page==='favorites') showFavorites()
      else home()
      if(first?mobile():collapsed) compact(true)
    }
    feeds=data.Feeds
    vehicles=data.Vehicles
    lastSuccess=now()
    syncStatus()
    if(page==='station') await refreshStation(requestID,selection)
    if(page==='line') lineRows()
    if(page==='ride' && selection) await refreshRide(requestID,selection.ID)
    update()
    tick()
    if($('about').open) showInfo()
    if(regionNames.some(a=>!feeds[a.id]) && performance.now()<120000) setTimeout(poll,4000)
    else if(regionNames.some(a=>!feeds[a.id]?.Updated) && remainingFastPolls>0) setTimeout(()=>poll(remainingFastPolls-1),3000)
    else setTimeout(()=>poll(0),20000)
  } catch(e){
    if(e.status===503 && !stations.length && performance.now()>8000){
      content.innerHTML='<p class="message">'+tr('Fahrpläne werden geladen. Die Regionen erscheinen nacheinander.','Loading timetables. Each region will appear as soon as it is ready.')+'</p>'
    }else if(e.status!==503){
      $('signal').textContent=tr('Offline','Offline')
      $('status').classList.remove('online')
      if(now()-lastSuccess>60) {
        vehicles=[]
        feeds={}
        update()
      }
      if(!stations.length) content.innerHTML=`<p class="message">${tr('Verbindung unterbrochen. Neuer Versuch …','Connection lost. Retrying …')}</p>`
    }
    setTimeout(poll,2500)
  }
}
initMap(clickMap,jump)
tick()
setInterval(tick,1000)
poll()

