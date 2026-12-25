import assert from 'node:assert/strict'
import test from 'node:test'
import { lookupPlace, matchPlaces, nearbyStops, nearTown, normalize, places } from '../web/places.js'

test('Beverstedt has a stable map link and smaller villages are searchable',()=>{
  const centre=lookupPlace('beverstedt')
  assert.equal(centre.Name,'Beverstedt')
  assert.equal(matchPlaces('beve')[0],centre)
  assert.deepEqual(matchPlaces(normalize(' BEVERSTEDT ')),[centre])
  assert.equal(lookupPlace('missing'),null)
  for(const name of ['Lunestedt','Appeln','Frelsdorf','Heerstedt','Wollingst']){
    assert.equal(matchPlaces(normalize(name))[0].Name,name)
  }
  assert.equal(matchPlaces('goettingen')[0].Name,'Göttingen')
  assert.equal(matchPlaces('hanover')[0].Name,'Hannover')
  assert.equal(nearTown(lookupPlace('hannover')),'')
})

test('Ambiguous place names use distinct links and geographical hints',()=>{
  const villages=matchPlaces('bokel')
  assert.ok(villages.length>1)
  assert.ok(villages.some(p=>nearTown(p)==='Beverstedt'))
  for(const p of places) assert.equal(lookupPlace(p.slug),p)
})

test('Nearby stops are ordered by distance even across network boundaries',()=>{
  const stops=[
    {Name:'Beverstedt Rathaus',Region:'bremen',Point:[53.43515,8.81894]},
    {Name:'Beverstedt Hindenburgstraße',Region:'bremen',Point:[53.43332,8.81862]},
    {Name:'Distant stop',Region:'niedersachsen',Point:[52.4,8.8]},
    {Name:'Nearby',Region:'niedersachsen',Point:[53.441,8.82]}
  ]
  const centre=lookupPlace('beverstedt')
  const results=nearbyStops(centre.Point,stops)
  assert.deepEqual(results.map(r=>r.id),[1,0,3])
  assert.ok(results[1].meters>100 && results[1].meters<150)
  assert.deepEqual(nearbyStops(centre.Point,[]),[])
})
