// API station numbers belong to a single timetable snapshot. Save stop
// names and coordinates so a refresh or a late network cannot change them.
export const favoritesKey='takt-favorites'

export function loadFavorites(){
  try{
    const saved=JSON.parse(localStorage.getItem(favoritesKey))
    if(Array.isArray(saved)) return saved.filter(s=>s && typeof s.Name==='string' && s.Name &&
      typeof s.Region==='string' && Array.isArray(s.Point) && s.Point.length===2 && s.Point.every(Number.isFinite))
  }catch{}
  return []
}

export function saveFavorites(stops){
  try{
    const data=stops.map(({Name,Region,Point})=>({Name,Region,Point}))
    localStorage.setItem(favoritesKey,JSON.stringify(data))
    return true
  }catch{
    return false
  }
}

// A shared interchange can move between networks as schedules load. Use
// the same 260 m limit as the map and prefer the nearest same-name stop.
const nameKey=s=>s.Name.toLowerCase().replace(/\bhauptbahnhof\b/g,'hbf').trim()
export function resolveFavorites(saved,stations){
  if(!saved.length) return []
  const byName=new Map(saved.map(s=>[nameKey(s),[]]))
  stations.forEach((s,id)=>byName.get(nameKey(s))?.push(id))
  return saved.map(s=>{
    const [lat,lon]=s.Point
    const scale=Math.cos(lat*Math.PI/180)
    let nearest=null,best=260
    for(const id of byName.get(nameKey(s))){
      const p=stations[id].Point
      const distance=111195*Math.hypot(lat-p[0],(lon-p[1])*scale)
      if(distance<=best){
        nearest=id
        best=distance
      }
    }
    return nearest
  })
}
