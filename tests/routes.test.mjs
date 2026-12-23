import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { test } from 'node:test'
import vm from 'node:vm'

const read = path => readFile(new URL('../' + path, import.meta.url),'utf8')
const scope = vm.createContext({crypto,TextEncoder})
vm.runInContext(await read('dist/extension/routes.js'),scope)
const {parse, promotion, same, digest} = scope.Routes
const gpt = 'https://chatgpt.com'
test('only selected host and route shapes participate', () => {
  for (const [site,path,app,kind] of [
    [gpt,'/','chatgpt','d'], [gpt,'/g/g-demo','chatgpt','d'],
    [gpt,'/c/abc-d_ef/','chatgpt','c'], [gpt,'/g/g-custom/c/abc-d_ef','chatgpt','c'],
    ['https://claude.ai','/new','claude_web','d'], ['https://claude.ai','/chat/123','claude_web','c'],
    ['https://gemini.google.com','/app','gemini','d'],
    ['https://gemini.google.com','/u/1/app/123','gemini','c']
  ]) {
    const route = parse(site,path)
    assert.equal(route?.kind,kind,path)
    assert.equal(route?.app,app,path)
  }
  for (const [site,path] of [
    [gpt,'/account'], [gpt,'/share/abc'], [gpt,'/c/a/b'], [gpt,'/settings'], [gpt,'/g/abc/project'],
    [gpt+'.example.com','/'], ['https://example.org','/c/abc'], ['http://chatgpt.com','/'],
    ['https://gemini.google.com','/'], ['https://claude.ai','/settings']
  ]) assert.equal(parse(site,path),null)
})
test('draft promotion is one-way and excludes links and traversal', () => {
  const draft = parse(gpt,'/'), chat = parse(gpt,'/c/xyz')
  assert.ok(same(chat,parse(gpt,'/g/demo/c/xyz')))
  assert.ok(!same(chat,parse(gpt,'/c/abc')))
  for(const type of ['replace','push']) {
    assert.ok(promotion(draft,chat,type,false))
    assert.ok(!promotion(draft,chat,type,true))
    assert.ok(!promotion(chat,draft,type,false))
    assert.ok(!promotion(chat,parse(gpt,'/c/abc'),type,false))
  }
  assert.ok(!promotion(draft,chat,'traverse',false))
  assert.ok(!promotion(draft,chat,'load',false))
})
test('bounded opaque digest',async () => {
  assert.match(await digest('x'),/^[a-f0-9]{32}$/)
  assert.notEqual(await digest('x'),await digest('y'))
})
test('native allowlist matches the unpacked extension and permissions stay narrow', async () => {
  const m = JSON.parse(await read('dist/extension/manifest.json'))
  const hash = createHash('sha256').update(Buffer.from(m.key,'base64')).digest('hex')
  const id = hash.slice(0,32).replace(/./g,n=>String.fromCharCode(97+parseInt(n,16)))
  assert.ok((await read('internal/native/identity.go')).includes('chrome-extension://' + id + '/'))
  assert.deepEqual(m.permissions,['nativeMessaging','storage'])
  assert.deepEqual(m.content_scripts[0].matches,[
    'https://chatgpt.com/*','https://claude.ai/*','https://gemini.google.com/*'
  ])
  assert.equal(m.content_scripts.length,1)
  assert.equal(m.host_permissions,undefined)
  assert.equal(m.externally_connectable,undefined)
  assert.equal(m.web_accessible_resources,undefined)
})
