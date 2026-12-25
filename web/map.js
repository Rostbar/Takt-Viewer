import { $, modes, now, delay, city, cities, tr, icon, place } from './ui.js'
import { places, lookupPlace } from './places.js'

const canvas=$('traffic')
const ctx=canvas.getContext('2d')
const root=$('map')
const areas=Object.values(cities)
// The regional shortcuts zoom to stations without changing the timetable
// or filters. Hannover is also the anchor of the regional overview pin.
const beverstedt=lookupPlace('beverstedt')
const towns=[
  ['Hannover',cities.niedersachsen.center],['Braunschweig',[52.2522,10.5404]],
  ['Oldenburg',[53.144,8.223]],['Osnabrück',[52.2731,8.0608]],
  ['Göttingen',[51.5367,9.9263]],['Emden',[53.3693,7.1954]],
  ['Lüneburg',[53.2498,10.4199]],['Bremen',cities.bremen.center],['Hamburg',cities.hamburg.center],
  [beverstedt.Name,beverstedt.Point,beverstedt]
].map(([Name,Point,target])=>({Name,Point,target}))
const townButtons=[]
const compact=()=>window.innerWidth<=720
const xy=p=>[p[1],p[0]]
function padding(){
  const overview=city.id==='all' && (mode==='all' || (mode==='plan' && !route.length))
  if(compact()){
    const sheet= Math.min($('panel').getBoundingClientRect().height+50,innerHeight*.59)
    // Reserve room for the city pins while the initial loading panel is open.
    if(overview) return {left:40, right:88, top:90, bottom:Math.min(sheet,innerHeight*.32)}
    return {left:27, right:63, top:72, bottom:sheet}
  }
  if(overview) return {left:425, right:103, top:94, bottom:65}
  return {left:409, right:82, top:72, bottom:65}
}

let project, fitBounds, changeZoom, setCenter, getZoom, getBounds, activeMap
let stations=[], vehicles=[], filters=new Set(Object.keys(modes)), showStops=true
let mode='all', selection=null, route=[], hitAreas=[], hover=null, handler
let redrawNeeded=true, width=0, height=0
const invalidate=()=>{redrawNeeded=true}

function leaflet(){
  $('vectorCredit').hidden=true
  root.replaceChildren()
  root.className='raster'
  const map=L.map(root,{zoomControl:false,attributionControl:false,minZoom:3,maxZoom:19})
  activeMap=map
  L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png',{maxZoom:19}).addTo(map)
  project=point=>map.latLngToContainerPoint(point)
  getZoom=()=>map.getZoom()
  getBounds=()=>map.getBounds()
  fitBounds=points=>{
    const p=padding()
    map.fitBounds(points,{paddingTopLeft:[p.left,p.top],paddingBottomRight:[p.right,p.bottom],maxZoom:16,animate:false})
  }
  changeZoom=delta=>map.setZoom(map.getZoom()+delta,{animate:false})
  setCenter=(point,z)=> {
    const p=padding()
    const offset=L.point((p.right-p.left)/2,(p.bottom-p.top)/2)
    map.setView(map.unproject(map.project(point,z).add(offset),z),z,{animate:false})
  }
  map.on('move zoom resize',invalidate)
  map.on('click',e=>selectAt(e.containerPoint))
  focusCity()
}

async function vector(){
  const response=await fetch('https://tiles.openfreemap.org/styles/positron',{signal:AbortSignal.timeout(6000)})
  if(!response.ok) throw new Error('Basemap unavailable')
  const style=await response.json()
  const fills={background:'#f7f6f2',water:'#aed5ef',park:'#cee5ce',landcover_wood:'#c9dfc6',
    building:'#e5e3df',landuse_residential:'#efeeeb'}
  for(const layer of style.layers){
    if(fills[layer.id] && layer.type==='fill') {
      layer.paint['fill-color']=fills[layer.id]
      layer.paint['fill-opacity']=1
    }
    if(layer.type==='background') layer.paint['background-color']=fills.background
    if(layer.id.startsWith('label_') && layer.paint) layer.paint['text-color']='#616b77'
    if(layer.id==='waterway') layer.paint['line-color']=fills.water
  }
  const map=new maplibregl.Map({
    container:root,style,center:xy(city.center),zoom:city.bounds?6:13.05,minZoom:2,maxZoom:18,
    attributionControl:false,dragRotate:false,pitchWithRotate:false,touchPitch:false,
    renderWorldCopies:false,canvasContextAttributes:{antialias:true}
  })
  map.touchZoomRotate.disableRotation()
  activeMap=map
  project=p=>map.project(xy(p))
  getZoom=()=>map.getZoom()+1
  getBounds=()=>map.getBounds()
  fitBounds=points=> {
    const box=new maplibregl.LngLatBounds()
    for(const point of points) box.extend(xy(point))
    map.fitBounds(box,{padding:padding(),maxZoom:15,duration:450,retainPadding:false})
  }
  changeZoom=delta=>map.zoomTo(map.getZoom()+delta,{duration:220})
  setCenter=(p,z)=>{
    const pad=padding()
    map.jumpTo({center:xy(p),zoom:z-1})
    map.panBy([(pad.right-pad.left)/2,(pad.bottom-pad.top)/2],{duration:0})
  }
  focusCity()
  map.on('move',invalidate)
  map.on('rotate',invalidate)
  map.on('click',event=>selectAt(event.point))
  let loaded=false
  map.once('load',()=>{loaded=true})
  setTimeout(()=>{
    if(!loaded && map===activeMap && !map.areTilesLoaded()){
      map.remove()
      leaflet()
      refreshView()
    }
  },15000)
}

function refreshView(){
  if(mode==='ride' && selection) fitBounds(selection.Path)
  else if(mode==='plan' && route.length) fitBounds(route.flatMap(section=>section.points))
  else if(mode==='station') setCenter(stations[selection].Point,16)
  else if(mode==='line' && vehicles.length) fitBounds(vehicles.flatMap(v=>v.Path))
  else focusCity()
}

export function focusCity(){
  if(!project) return
  if(place) setCenter(place.Point,place.level===0?14.2:15)
  else if(city.bounds) fitBounds(city.bounds)
  else setCenter(city.center,14.2)
}

export async function initMap(click,jump){
  for(const area of areas) {
    const button=document.createElement('button')
    button.className='areaPin card'
    button.id='pin-'+area.id
    button.hidden=true
    button.innerHTML=area.name+' <b>…</b>'+icon('right')
    button.onclick=()=>jump(area.id)
    $('cities').appendChild(button)
  }
  // Reuse a small number of clickable labels as the user pans across villages.
  for(let i=0;i<towns.length;i++){
    const button=document.createElement('button')
    button.className='areaPin townPin card'
    button.hidden=true
    button.onclick=()=>button.targetPlace?jump('niedersachsen',button.targetPlace):setCenter(button.point,14.2)
    townButtons.push(button)
    $('cities').appendChild(button)
  }
  handler=click
  try {
    if(!window.maplibregl || !document.createElement('canvas').getContext('webgl2')) leaflet()
    else await vector()
  } catch {leaflet()}
  $('overview').onclick=()=>jump('all')
  $('central').onclick=refreshView
  $('plus').onclick=()=>changeZoom(1)
  $('minus').onclick=()=>changeZoom(-1)
  root.addEventListener('mousemove',e=>updateHover(hitTest(e.clientX,e.clientY)))
  root.addEventListener('mouseleave',()=>updateHover(null))
  root.addEventListener('pointerdown',()=>updateHover(null))
  window.addEventListener('resize',resize)
  new ResizeObserver(invalidate).observe($('panel'))
  resize()
  if(mode!=='all') refreshView()
  requestAnimationFrame(draw)
}

function resize(){
  width=innerWidth
  height=innerHeight
  const factor=Math.min(2,window.devicePixelRatio || 1)
  canvas.width=width*factor
  canvas.height=height*factor
  ctx.setTransform(factor,0,0,factor,0,0)
  invalidate()
}

export function updateMap(data,focus=false){
  mode=data.mode
  selection=data.selection
  stations=data.stations
  filters=data.filters
  showStops=data.showStops
  vehicles=data.vehicles
  route=data.route || []
  if(focus && project) refreshView()
  if(focus) updateHover(null)
  invalidate()
}

function hitTest(x,y){
  let closest, best=Infinity
  for(const item of hitAreas) {
    const dx=Math.abs(item.x-x), dy=Math.abs(item.y-y)
    if(dx>item.rx || dy>item.ry) continue
    const dist=Math.hypot(dx,dy) - (item.ride ? 6 : 0)
    if(dist<best) {closest=item; best=dist}
  }
  return closest
}

function updateHover(item){
  hover=item
  root.style.setProperty('--pointer',item?'pointer':'grab')
  $('tip').hidden=!item
  if(item) {
    const ride=item.ride
    $('tip').textContent=ride ? ride.Line+' → '+ride.Head+' · '+delay(item.next) : stations[item.id].Name
    $('tip').style.left=Math.min(width-$('tip').offsetWidth-10,Math.max(10,item.x-$('tip').offsetWidth/2))+'px'
    $('tip').style.top=(item.y<65?item.y+24:item.y-$('tip').offsetHeight-24)+'px'
  }
  invalidate()
}

function selectAt(p){
  const item=hitTest(p.x,p.y)
  updateHover(null)
  if(item) handler(item)
}

// Fraction of time on the current leg becomes a fraction of travelled distance.
// Stops are projected onto the path server-side in travel order.
export function position(ride,time){
  const {Stops:stops,Path:path}=ride
  if(!stops.length || time<ride.Start || time>=stops.at(-1).Arr) return null
  let i=1
  while(i<stops.length-1 && time>=stops[i].Arr) i++
  const prev=stops[i-1],next=stops[i]
  const progress=Math.max(0,Math.min(1,(time-prev.Dep)/Math.max(1,next.Arr-prev.Dep)))
  if(!ride.dist){
    const dist=[0]
    for(let j=1;j<path.length;j++){
      const a=path[j-1],b=path[j]
      const dx=(b[1]-a[1])*Math.cos(a[0]*Math.PI/180)
      dist.push(dist[j-1]+Math.hypot(b[0]-a[0],dx))
    }
    ride.dist=dist
  }
  const d=ride.dist
  const target=d[prev.Index]+(d[next.Index]-d[prev.Index])*progress
  let j=prev.Index
  while(j+1<next.Index && d[j+1]<=target) j++
  const a=path[j],b=path[j+1]||a
  const f=(target-d[j])/(d[j+1]-d[j]||1)
  const point=[a[0]+(b[0]-a[0])*f,a[1]+(b[1]-a[1])*f]
  return {point,next,prev,i,waiting:time<prev.Dep,angle:Math.atan2(a[0]-b[0],(b[1]-a[1])*.61)}
}

function stroke(points,color,weight,dash=[]){
  ctx.lineWidth=weight
  ctx.strokeStyle=color
  ctx.lineJoin='round'
  ctx.lineCap='round'
  ctx.setLineDash(dash)
  ctx.beginPath()
  points.forEach((point,i)=>{
    const p=project(point)
    if(i) ctx.lineTo(p.x,p.y)
    else ctx.moveTo(p.x,p.y)
  })
  ctx.stroke()
  ctx.setLineDash([])
}

function inView(p,margin=35) {
  return p.x>-margin && p.x<width+margin && p.y>-margin && p.y<height+margin
}

function circle(p,r,fill,border,weight){
  ctx.beginPath()
  ctx.arc(p.x,p.y,r,0,Math.PI*2)
  ctx.fillStyle=fill
  ctx.fill()
  if(weight){ctx.lineWidth=weight;ctx.strokeStyle=border;ctx.stroke()}
}

const labels=[]
const pendingLabels=[]
function stopMarker(id,point,color,size,name=false){
  const p=project(point)
  if(!inView(p)) return
  const active=hover?.id===id
  if(active) circle(p,12,'#24283728')
  circle(p,active?6:size,'white',color,size>=4?2:1.35)
  hitAreas.push({x:p.x,y:p.y,id,rx:10,ry:10})
  if(name) pendingLabels.push({p,size,label:stations[id].Name})
}

function drawName({p,size,label}){
  ctx.font='bold 12px DM, sans-serif'
  const len=ctx.measureText(label).width
  const gap=size+6
  const candidates=[
    [p.x+gap,p.y], [p.x-gap-len,p.y],
    [p.x-len/2,p.y-gap-6], [p.x-len/2,p.y+gap+6],
    [p.x+gap,p.y-gap-6], [p.x-gap-len,p.y+gap+6]
  ]
  const place=candidates.find(([x,y])=>{
    if(x<5 || x+len>width-5 || y<10 || y>height-12) return false
    if(labels.some(l=>Math.abs(l.y-y)<17 && l.x<x+len+5 && x<l.x+l.len+5)) return false
    return !hitAreas.some(h=>Math.abs(h.y-y)<(h.ride?19:11) && h.x>x-h.rx+2 && h.x<x+len+h.rx-2)
  })
  if(!place) return
  const [x,y]=place
  labels.push({x,y,len})
  ctx.strokeStyle='#fffffff2'
  ctx.lineWidth=3.5
  ctx.strokeText(label,x,y+4)
  ctx.fillStyle='#252630'
  ctx.fillText(label,x,y+4)
}

function drawTrack(journey){
  const color=modes[journey.Mode].color
  stroke(journey.Path,'#fff',8)
  if(journey.Mode==='ice'){
    // A leg with no intermediate rail points uses the direct fallback.
    for(let i=1;i<journey.Stops.length;i++){
      const a=journey.Stops[i-1].Index,b=journey.Stops[i].Index
      stroke(journey.Path.slice(a,b+1),color,5,b===a+1?[6,6]:[])
    }
  }else stroke(journey.Path,color,5)
  journey.Stops.forEach((stop,i)=>{
    const end=i===0||i===journey.Stops.length-1
    stopMarker(stop.Station,journey.Path[stop.Index],color,end?6.5:4.1,true)
  })
}

function drawStations(zoom){
  if(mode==='ride' && selection) {drawTrack(selection);return}
  if(mode==='plan' && route.length){
    for(const leg of route){
      if(leg.journey) drawTrack(leg.journey)
      else {
        stroke(leg.points,'#383d47',3,[4,6])
        stopMarker(leg.from,leg.points[0],'#383d47',5,true)
        stopMarker(leg.to,leg.points[1],'#383d47',5,true)
      }
    }
    return
  }
  if(mode==='station') {
    const point=stations[selection].Point
    circle(project(point),18,'#ffdc2880')
    stopMarker(selection,point,'#15171b',7,true)
  }
  const choosingStops=mode==='plan'
  // Long-distance stops are useful before individual streets are visible.
  const iceStops=zoom<(choosingStops?9.5:11.75)
  if(iceStops && (zoom<7 || (!choosingStops && (!filters.has('ice') || (zoom<9.5 && filters.size>1))))) return
  if(!choosingStops && (!showStops || mode==='line')) return
  const bounds=getBounds()
  stations.forEach((s,id)=>{
    if(iceStops && !s.Modes.includes('ice')) return
    if(!choosingStops && !s.Modes.some(m=>filters.has(m))) return
    const [lat,lon]=s.Point
    if(lat<bounds.getSouth() || lat>bounds.getNorth() || lon<bounds.getWest() || lon>bounds.getEast()) return
    if(choosingStops && (id===selection.from || id===selection.to)){
      circle(project(s.Point),13,'#ffdc2890')
      stopMarker(id,s.Point,'#1c1e24',6.5,true)
    }else if(iceStops){
      stopMarker(id,s.Point,modes.ice.color,3.8,zoom>=8.5)
    }else{
      stopMarker(id,s.Point,'#67727f',choosingStops ? 4.5 : zoom>=15?3.8:zoom>=13?3:2.1,zoom>=(choosingStops?14:place?15:16))
    }
  })
}

function vehicle(ride,pos,p,small,focused){
  const {Line:line,Mode:key}=ride
  const color=modes[key].color
  const fill=pos.next.Live?color:'#fff'
  const active=focused || hover?.ride?.ID===ride.ID
  ctx.save()
  ctx.translate(p.x,p.y)
  if(active) ctx.scale(1.15,1.15)
  if(small && !active){
    circle({x:0,y:0},4.6,fill,pos.next.Live?'white':color,1.7)
    hitAreas.push({ride,next:pos.next,x:p.x,y:p.y,rx:8,ry:8})
    ctx.restore()
    return
  }
  ctx.font='800 12px DM, sans-serif'
  const w=Math.max(30,Math.ceil(ctx.measureText(line).width)+14), h=22
  if(active) circle({x:0,y:0},25,color+'30')
  const border=pos.next.Live?'#fff':color
  const dx=Math.cos(pos.angle),dy=Math.sin(pos.angle)
  const radius=Math.min((w/2)/Math.abs(dx),(h/2)/Math.abs(dy))
  ctx.shadowColor='#17233344'
  ctx.shadowBlur=5
  ctx.shadowOffsetY=1.5
  ctx.beginPath()
  ctx.roundRect(-w/2,-h/2,w,h,7)
  ctx.fillStyle=fill
  ctx.fill()
  ctx.shadowColor='transparent'
  ctx.lineWidth=2
  ctx.strokeStyle=border
  ctx.stroke()
  if(!pos.waiting){
    ctx.save()
    ctx.rotate(pos.angle)
    ctx.beginPath()
    ctx.moveTo(radius-2,-4.7)
    ctx.lineTo(radius+6,0)
    ctx.lineTo(radius-2,4.7)
    ctx.lineJoin='round'
    ctx.stroke()
    ctx.fill()
    ctx.restore()
  }
  ctx.textAlign='center'
  ctx.textBaseline='middle'
  ctx.fillStyle=pos.next.Live?'white':color
  ctx.fillText(line,0,.7)
  ctx.restore()
  hitAreas.push({ride,next:pos.next,x:p.x,y:p.y,rx:w/2+3,ry:14})
}

// The towns are close together on a phone. Shift labels to either side
// of their stop or leave them out until there is room at a higher zoom.
function townPins(zoom){
  const mobile=compact()
  const left=mobile?6:383, right=width-(mobile?56:10)
  const bottom=mobile?$('panel').getBoundingClientRect().top-10:height-28
  const boxes=[]
  ctx.font='750 12px DM, Arial, sans-serif'
  const detail=zoom>=9.5
  const bounds=getBounds()
  const south=bounds.getSouth(),north=bounds.getNorth(),west=bounds.getWest(),east=bounds.getEast()
  for(const town of detail?places:towns){
    if(boxes.length===townButtons.length) break
    const {Name:name,Point:point}=town
    if(point[0]<south || point[0]>north || point[1]<west || point[1]>east) continue
    const p=project(point)
    if(p.x<left || p.x>right || p.y<65 || p.y>bottom) continue
    const w=Math.ceil(ctx.measureText(name).width)+19
    if(w>right-left) continue
    if(detail && boxes.some(b=>Math.abs(b.cx-p.x)<145 && Math.abs(b.cy-p.y)<95)) continue
    // Emden and Oldenburg otherwise stack at phone-sized scales.
    const below=mobile && name==='Oldenburg'
    for(const down of [below,!below]){
      const x=Math.max(left,Math.min(p.x-w/2,right-w))
      const y=p.y+(down?9:-38)
      if(y<58 || y+29>bottom || boxes.some(b=>Math.abs(b.y-y)<35 && x<b.right+6 && b.x<x+w+6)) continue
      const button=townButtons[boxes.length]
      button.id='town-'+(detail?town.slug:name)
      button.point=point
      button.targetPlace=detail?town:town.target
      if(button.textContent!==name) button.textContent=name
      button.style.width=w+'px'
      button.style.left=Math.round(p.x)+'px'
      button.style.top=Math.round(p.y)+'px'
      button.style.setProperty('--anchor',Math.round(p.x-x)+'px')
      button.classList.toggle('below',down)
      button.hidden=false
      boxes.push({x,y,right:x+w,cx:p.x,cy:p.y})
      break
    }
  }
}

// The labels refer to each network's active trips, including trips
// continuing outside the city. Marker positions stay geographically exact.
function areaPins(zoom){
  const show=zoom<(city.id==='niedersachsen'?11.75:9.5) && city.id!=='ice' && (mode==='all' || (mode==='plan' && !route.length))
  $('cities').hidden=!show
  if(!show) return
  for(const button of townButtons){
    button.hidden=true
    button.removeAttribute('id')
  }
  if(city.id==='niedersachsen'){
    for(const area of areas) $('pin-'+area.id).hidden=true
    townPins(zoom)
    return
  }
  // At low zoom, place Hamburg and Bremen side by side to clear Dortmund.
  const split=zoom<5.8
  $('cities').classList.toggle('splitPins',split)
  $('cities').classList.toggle('compactPins',compact() || zoom<6.35)
  $('cities').classList.toggle('shortPins',zoom<6.35)
  for(const area of areas){
    const button=$('pin-'+area.id), p=project(area.center)
    const state=area.id==='niedersachsen'
    // Keep the full state name clear of the neighbouring city pins.
    button.hidden=!inView(p,0) || (state && (split || p.x+193>width-(compact()?56:8)))
    if(button.hidden) continue
    const down=state || area.id==='koeln' || area.id===(split?'berlin':'bremen')
    button.style.left=Math.round(p.x)+'px'
    button.style.top=Math.round(p.y)+'px'
    button.classList.toggle('below',down)
  }
}

export function updatePins(totals,feeds){
  for(const area of areas){
    const el=$('pin-'+area.id)
    const total=feeds[area.id]?totals[area.id].toLocaleString(document.documentElement.lang):'…'
    if(el.firstChild.textContent.trim()!==area.name) el.firstChild.textContent=area.name+' '
    el.querySelector('b').textContent=total
    el.title=area.name+' · '+total+tr(' Fahrten anzeigen',' trips, zoom in')
  }
}

let lastFrame=0
function draw(stamp){
  requestAnimationFrame(draw)
  if(!redrawNeeded && stamp-lastFrame<75) return
  lastFrame=stamp
  const zoom=getZoom()
  if(redrawNeeded) areaPins(zoom)
  redrawNeeded=false
  ctx.clearRect(0,0,width,height)
  labels.length=0
  pendingLabels.length=0
  hitAreas=[]
  const time=now()
  drawStations(zoom)
  const visible=[]
  const occupied=[]
  const bounds=getBounds()
  for(const ride of vehicles) {
    if(mode!=='ride' && mode!=='line' && !filters.has(ride.Mode)) continue
    const pos=position(ride,time)
    if(!pos) continue
    const [lat,lon]=pos.point
    if(lat<bounds.getSouth() || lat>bounds.getNorth() || lon<bounds.getWest() || lon>bounds.getEast()) continue
    const p=project(pos.point)
    if(!inView(p)) continue
    if(zoom<9.5 && mode==='all' && ride.Mode!=='ice'){
      const color=modes[ride.Mode].color
      circle(p,zoom<8?2.45:3.3,pos.next.Live?color:'#fff',pos.next.Live?'#fff':color,pos.next.Live ? .65 : 1.3)
      hitAreas.push({ride,next:pos.next,x:p.x,y:p.y,rx:5,ry:5})
      continue
    }
    const ice=ride.Mode==='ice'
    const minLabelZoom=ice?(filters.size===1 || mode==='line'?7:9.5):11.8
    const small=zoom<minLabelZoom || (zoom<15.5 && occupied.some(q=>Math.abs(q.x-p.x)<(ice?64:39) && Math.abs(q.y-p.y)<26))
    if(!small) occupied.push(p)
    visible.push({ride,pos,p,small})
  }
  const order=v=>v.ride.ID===hover?.ride?.ID ? 2 : v.small ? 0 : 1
  visible.sort((a,b)=>order(a)-order(b))
  for(const v of visible) vehicle(v.ride,v.pos,v.p,v.small,mode==='ride')
  pendingLabels.sort((a,b)=>b.size-a.size)
  pendingLabels.forEach(drawName)
}

