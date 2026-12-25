import settlements from './place-data.js'

export function normalize(text) {
  return text.toLowerCase().replace(/ß/g,'ss').normalize('NFD').replace(/\p{Diacritic}/gu,'').replace(/[^a-z0-9]/g,'')
}

const aliases={hannover:'hanover',braunschweig:'brunswick'}
const names=new Set(),duplicates=new Set()
export const places=settlements.map(([Name,lat,lon,level,node])=>{
  const key=normalize(Name)
  if(names.has(key)) duplicates.add(key)
  names.add(key)
  const ascii=normalize(Name.toLowerCase().replace(/ä/g,'ae').replace(/ö/g,'oe').replace(/ü/g,'ue'))
  return {Name,key,alias:aliases[key]||ascii,Point:[lat,lon],level,node}
})
const towns=places.filter(p=>p.level<=1)
const links=new Map()
for(const p of places){
  // Use the stable OSM node number to disambiguate e.g. the different Bokels.
  p.slug=p.level!==0 && duplicates.has(p.key)?p.key+'-'+p.node:p.key
  links.set(p.slug,p)
}
export const lookupPlace=slug=>links.get(slug?.toLowerCase())||null

export function matchPlaces(q){
  if(q.length<2) return []
  const exact=[],prefix=[]
  for(const p of places){
    if(p.key===q || p.alias===q) exact.push(p)
    else if(q.length>=3 && prefix.length<3 && (p.key.startsWith(q)||p.alias.startsWith(q))) prefix.push(p)
  }
  return exact.length?exact:prefix
}

function distance([lat,lon],[a,b]){
  return 111195*Math.hypot(lat-a,(lon-b)*Math.cos(lat*Math.PI/180))
}

// A nearby town is a geographical hint, not an administrative assignment.
export function nearTown(p){
  if(p.level===0 || !duplicates.has(p.key)) return ''
  let nearest='',best=Infinity
  for(const town of towns){
    if(town.key===p.key) continue
    const meters=distance(p.Point,town.Point)
    if(meters<best){nearest=town.Name;best=meters}
  }
  return nearest
}

export function nearbyStops(point,stations){
  const stops=[]
  stations.forEach((s,id)=>{
    if(Math.abs(s.Point[0]-point[0])>.045 || Math.abs(s.Point[1]-point[1])>.08) return
    const meters=distance(point,s.Point)
    if(meters<=5000) stops.push({id,meters})
  })
  stops.sort((a,b)=>a.meters-b.meters)
  const local=stops.filter(s=>s.meters<=2000)
  return local.length>=3?local.slice(0,20):stops.slice(0,3)
}
