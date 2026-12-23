import assert from 'node:assert/strict'
import test from 'node:test'
import { favoritesKey, loadFavorites, resolveFavorites, saveFavorites } from '../web/favorites.js'

const hub={Name:'Köln Hbf',Point:[50.943,6.959],Region:'koeln'}
const other={Name:'Köln Hbf',Point:[51.01,7.15],Region:'koeln'}

test('A saved stop survives reindexing and partial timetable loading',()=>{
  const saved=[hub]
  assert.deepEqual(resolveFavorites(saved,[other]),[null])
  const moved={Name:'Köln Hauptbahnhof',Point:[50.9431,6.959],Region:'ice'}
  assert.deepEqual(resolveFavorites(saved,[other,moved]),[1])
  assert.deepEqual(resolveFavorites(saved,[hub,other,moved]),[0])
})

test('Store only stable fields and tolerate blocked or malformed storage',()=>{
  const values=new Map()
  Object.defineProperty(globalThis,'localStorage',{configurable:true,value:{
    setItem:(key,value)=>values.set(key,value),
    getItem:key=>values.get(key)
  }})
  try{
    assert.equal(saveFavorites([{...hub,id:777,Modes:['ice']}]),true)
    assert.deepEqual(loadFavorites(),[hub])
    assert.equal(saveFavorites([]),true)
    assert.deepEqual(loadFavorites(),[])
    values.set(favoritesKey,'[null,{"Name":"missing location"}]')
    assert.deepEqual(loadFavorites(),[])
    values.set(favoritesKey,'malformed')
    assert.deepEqual(loadFavorites(),[])
    localStorage.setItem=()=>{throw new Error('Storage disabled')}
    assert.equal(saveFavorites([hub]),false)
  }finally{ delete globalThis.localStorage }
})
