import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import { once } from 'node:events'
import { mkdtemp, mkdir, readFile, readdir, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium } from 'playwright'

const root = resolve(import.meta.dirname, '..')
const bin = join(root, 'bin', 'singleflight')
const extension = join(root, 'dist', 'extension')
const manifest = JSON.parse(await readFile(join(extension, 'manifest.json')))
const id = createHash('sha256').update(Buffer.from(manifest.key, 'base64')).digest('hex')
  .slice(0,32).replace(/./g, n => String.fromCharCode(97 + parseInt(n,16)))
const base = 'https://chatgpt.com'
const fixture = await readFile(join(root, 'tests', 'fixture.html'), 'utf8')
const withSafari = process.platform === 'darwin' && process.env.SF_WITH_SAFARI === '1'
const home = await mkdtemp(join(tmpdir(), withSafari ? 'sf-safari-mv3-' : 'singleflight-browser-'))
const data = join(home, '.config/singleflight')
const env = {
  HOME: home, SINGLEFLIGHT_HOME: data, SINGLEFLIGHT_NO_DISCOVERY: '1', XDG_CONFIG_HOME: join(home, '.config'),
  PATH: '/usr/bin:/bin', LANG: 'en_US.UTF-8', TMPDIR: home
}
const cli = (...args) => execFileSync(bin, args, { env, encoding: 'utf8', timeout: 5000, stdio: 'pipe' })
const status = () => JSON.parse(cli('status', '--json'))
const sessions = () => status().sessions
const profile = process.platform === 'darwin'
  ? join(home, 'Library/Application Support/Google/ChromeForTesting')
  : join(home, '.config/google-chrome-for-testing')
const screenshots = join(root, 'test-results')
const configure = raw => writeFile(join(data, 'config.toml'), raw, {mode: 0o600})
const readLedger = async () => JSON.parse(await readFile(join(data, 'state.json'), 'utf8'))
await mkdir(screenshots, { recursive: true })
const pages = new WeakMap()
const issues = []

async function until(fn, label, timeout = 5500) {
  const start = Date.now()
  while (Date.now() - start < timeout) {
    if (await fn()) return
    await delay(60)
  }
  throw new Error('Timed out waiting for ' + label + ', status ' + JSON.stringify(status()))
}

async function tree(page) {
  if (!pages.has(page)) pages.set(page, await page.context().newCDPSession(page))
  const {nodes} = await pages.get(page).send('Accessibility.getFullAXTree')
  return nodes.filter(n => !n.ignored).map(n => [
    n.role?.value, n.name?.value,
    n.properties?.some(p => p.name === 'focused' && p.value?.value)
  ])
}
// Exercise keyboard-accessible actions inside the closed shadow root
// without exposing any test-only API in the shipping extension.
async function activate(page, label) {
  await expectText(page, label)
  for (let n=0; n<12; n++) {
    if ((await tree(page)).some(([role,name,focused]) => role==='button' && name===label && focused)) {
      await page.keyboard.press('Enter')
      return
    }
    await page.keyboard.press('Tab')
  }
  assert.fail('Button could not be reached with Tab: ' + label)
}
async function visible(page, text) {
  return (await tree(page)).some(([, name]) => name?.includes(text))
}
async function expectText(page, text) {
  try { await until(() => visible(page, text), text) }
  catch (err) { console.error(await tree(page)); throw err }
}
async function unblocked(page) {
  await until(async () => !(await visible(page, 'in flight')) && !(await visible(page, 'unguarded')), 'open chat')
  await page.locator('textarea').focus()
  assert.equal(await page.evaluate(() => document.activeElement.tagName), 'TEXTAREA')
}
async function screenshot(page, name) {
  await page.screenshot({path: join(screenshots, name + '.png')})
}
async function assertPrivate(worker) {
  const contents = [JSON.stringify(await worker.evaluate(() => chrome.storage.session.get(null)))]
  assert.deepEqual(await worker.evaluate(() => chrome.storage.local.get(null)), {})
  assert.deepEqual(await worker.evaluate(() => chrome.storage.sync.get(null)), {})
  for (const file of await readdir(data)) contents.push(await readFile(join(data,file),'utf8'))
  const secret = /fresh-thread-id|another-history-item|PRIVATE_|chatgpt\.com|\/c\/|new-thread-secret|[?&]token=/
  for (const str of contents) assert.doesNotMatch(str, secret)
}
let context
let agent
try {
  cli('init', '--browser', 'chrome-for-testing')
  const fake = join(home, 'claude')
  await writeFile(fake, '#!/bin/sh\nprintf "ready\\n"\nread -r line\n', {mode:0o700})
  context = await chromium.launchPersistentContext(profile, {
    env, channel:'chromium', headless:true, colorScheme:'light',
    viewport:{width:1200,height:850},
    args:[
      '--disable-extensions-except=' + extension, '--load-extension=' + extension,
      '--host-resolver-rules=MAP * ~NOTFOUND', '--no-first-run'
    ]
  })
  context.setDefaultTimeout(6000)
  context.on('page', p => p.on('pageerror', err => issues.push(err.message)))
  await context.route('**/*', route => {
    const url = new URL(route.request().url())
    if (url.protocol === 'chrome-extension:') return route.continue()
    if (route.request().resourceType() !== 'document') return route.abort()
    return route.fulfill({ contentType:'text/html', body: fixture })
  })
  const worker = context.serviceWorkers()[0] ?? await context.waitForEvent('serviceworker')
  assert.equal(worker.url(), 'chrome-extension://' + id + '/worker.js')
  const ping = await worker.evaluate(async () => {
    try { return await chrome.runtime.sendNativeMessage('org.singleflight.host', { op: 'status' }) }
    catch (error) { return {error:String(error)} }
  })
  assert.equal(ping.state, 'ready', JSON.stringify(ping))
  console.log('ok · authorized MV3 worker ↔ native host')
  const page = await context.newPage()
  await page.goto(base + '/?q=PRIVATE_PROMPT_TEXT')
  await until(() => sessions().length === 1, 'draft registration')
  const original = sessions()[0].id
  await page.reload()
  await unblocked(page)
  await page.getByText('Send').click()
  await until(async () => (await readFile(join(data,'state.json'),'utf8')).includes('"key": "c'), 'draft promotion')
  assert.equal(sessions()[0].id, original)
  await page.reload()
  await unblocked(page)
  assert.equal(sessions()[0].id, original)
  console.log('ok · draft promotion, refresh and identity')
  const duplicate = await context.newPage()
  await duplicate.goto(base + '/c/fresh-thread-id')
  await until(async () => Object.keys(JSON.parse(await readFile(join(data, 'state.json'))).sessions[0].holders).length === 2, 'shared holders')
  assert.equal(sessions().length, 1)
  await duplicate.close()
  await page.bringToFront()
  await page.getByLabel('Draft').fill('PRIVATE_UNSENT_DRAFT')
  await page.getByText('Existing conversation').click()
  await expectText(page, 'in flight')
  assert.equal(await page.getByLabel('Draft').inputValue(), 'PRIVATE_UNSENT_DRAFT')
  await screenshot(page,'light')
  await page.emulateMedia({colorScheme:'dark'})
  await screenshot(page,'dark')
  await page.setViewportSize({width:375,height:720})
  await screenshot(page,'mobile')
  await page.setViewportSize({width:1200,height:850})
  await page.emulateMedia({colorScheme:'light'})
  await page.keyboard.press('Escape')
  await expectText(page,'This page is still open')
  const originalOpened = context.waitForEvent('page')
  await activate(page, 'Open original chat')
  const reopened = await originalOpened
  await reopened.waitForURL(base + '/c/fresh-thread-id')
  await until(async () => Object.keys((await readLedger()).sessions[0].holders).length === 2, 'return attaches original')
  assert.equal(sessions().length, 1)
  assert.equal(sessions()[0].id, original)
  await reopened.close()
  await page.bringToFront()
  await expectText(page,'in flight')
  assert.equal(await page.getByLabel('Draft').inputValue(), 'PRIVATE_UNSENT_DRAFT')
  await page.goBack()
  await unblocked(page)
  assert.equal(await page.getByLabel('Draft').inputValue(), 'PRIVATE_UNSENT_DRAFT')
  await page.getByText('New chat').click()
  await expectText(page,'in flight')
  await page.goBack()
  await unblocked(page)
  console.log('ok · duplicates, SPA switches, Back and unsent draft preservation')
  const other = await context.newPage()
  await other.goto(base + '/c/new-thread-secret')
  await expectText(other, 'Return to session')
  await assertPrivate(worker)
  await screenshot(other, 'return')
  await activate(other,'Return to session')
  await until(async () => await page.evaluate(() => document.hasFocus()), 'return to original tab')
  await other.bringToFront()
  await expectText(other, 'Return to session')
  const opened = context.waitForEvent('page')
  await activate(other,'Save idea for later')
  const idea = await opened
  await idea.waitForURL('chrome-extension://' + id + '/idea.html')
  await idea.locator('input').fill('Verify the boundary case')
  await idea.setViewportSize({width:480, height:270})
  await screenshot(idea, 'park')
  await idea.keyboard.press('Enter')
  await until(() => idea.isClosed(), 'saved idea')
  assert.match(cli('ideas'), /Verify the boundary case/)
  await other.close()
  assert.throws(() => cli('run', '--', fake), { status:75 })
  assert.equal(sessions()[0].id, original)
  console.log('ok · cross-tab return, isolated idea entry, privacy and browser → CLI denial')
  await page.close()
  await until(() => sessions().length === 0, 'last holder released')

  agent = spawn(bin, ['run','--',fake], {env,stdio:'pipe'})
  await once(agent.stdout,'data', { signal:AbortSignal.timeout(6000) })
  assert.equal(sessions()[0].name, 'Claude Code')
  await configure('[behavior]\noverride_delay_seconds = 2\n')
  const chat = await context.newPage()
  await chat.goto(base + '/')
  await expectText(chat,'Claude Code')
  await screenshot(chat,'terminal-active')
  await expectText(chat, 'Override in')
  const beforeOverride = sessions()[0].id
  await expectText(chat, 'Override once')
  assert.equal(sessions().length, 1) // waiting alone does not override
  await activate(chat,'Override once')
  await until(() => sessions().length === 2, 'explicit extra browser slot')
  assert.equal(sessions()[0].id, beforeOverride)
  assert.equal(sessions()[1].override, true)
  assert.equal(agent.exitCode, null)
  await unblocked(chat)
  // Load the actual toolbar document in a background tab with the tested
  // chat selected, as it would be when opening the extension action.
  const menuOpened = context.waitForEvent('page')
  await worker.evaluate(() => chrome.tabs.create({ active:false, url:chrome.runtime.getURL('popup.html') }))
  const menu = await menuOpened
  await menu.getByText('0/1 slots available').waitFor()
  await menu.locator('#release').waitFor()
  await menu.locator('main').screenshot({ path:join(screenshots,'menu.png') })
  await menu.locator('#release').click()
  await until(() => sessions().length === 1, 'release from toolbar')
  assert.equal(sessions()[0].id, beforeOverride)
  assert.equal(agent.exitCode, null)
  await menu.close()
  await chat.bringToFront()
  await expectText(chat, 'no longer counted')
  await chat.reload()
  await expectText(chat, 'Claude Code')
  console.log('ok · deliberate browser override, toolbar release and intact terminal')
  const unrelated = await context.newPage()
  await unrelated.goto('https://example.invalid/test')
  await unrelated.getByLabel('Draft').fill('Ordinary tab')
  assert.equal(await unrelated.getByLabel('Draft').inputValue(), 'Ordinary tab')
  assert.equal(await visible(unrelated,'singleflight'), false)
  await unrelated.close()
  const exited = once(agent, 'exit')
  agent.stdin.end('\n')
  await exited
  agent = undefined
  await chat.bringToFront()
  await until(() => sessions()[0]?.name !== 'Claude Code', 'agent exit')
  if (!sessions().length) await activate(chat, 'Check again')
  await until(() => sessions()[0]?.name === 'ChatGPT', 'retry')
  await unblocked(chat)
  console.log('ok · CLI → browser denial, unrelated tabs and recovery')
  await chat.getByText('Existing conversation').click()
  await expectText(chat,'in flight')
  await chat.reload()
  await expectText(chat,'in flight')
  assert.match((await readLedger()).sessions[0].key, /^d/)
  await chat.goto(base + '/settings')
  await until(() => sessions().length === 0, 'unsupported route')
  await chat.getByLabel('Draft').fill('ordinary settings')
  console.log('ok · history links from a draft are switches, including on refresh')

  for (const [origin, start, route, title] of [
    ['https://claude.ai','/new','/chat/demo-thread','Claude.ai'],
    ['https://gemini.google.com','/app','/app/demo-thread','Gemini']
  ]) {
    await chat.goto(origin + start)
    await until(() => sessions()[0]?.name === title, title + ' registration')
    const prior = sessions()[0].id
    await chat.evaluate(path => history.pushState({},'',path), route)
    await until(async () => (await readLedger()).sessions?.[0]?.key.startsWith('c'), title + ' promotion')
    await chat.evaluate(path => history.pushState({},'',path), route + '-two')
    await expectText(chat,'in flight')
    assert.equal(sessions()[0].id, prior)
    await chat.goto('https://example.invalid/leave')
    await until(() => !sessions().length, title + ' departure')
    console.log('ok · ' + title + ' fixture, promotion, switch and leave')
  }
  await configure('[applications]\nchatgpt=false\n')
  await chat.goto(base + '/c/disabled')
  await until(async () => await worker.evaluate(async () =>
    Object.values(await chrome.storage.session.get(null)).some(v => v?.app === 'chatgpt' && !v.held)), 'application bypass')
  await unblocked(chat)
  assert.equal(sessions().length, 0)
  await configure('[behavior]\noverride_delay_seconds=1\n')
  await chat.reload()
  await until(() => sessions().length === 1, 're-enabled application')
  const kept = sessions()[0].id
  await chat.evaluate(() => {
    for (let i=0; i<12; i++) history.pushState({}, '', '/c/navigation-' + i)
    history.pushState({}, '', '/c/disabled')
  })
  await until(async () => await worker.evaluate(async id =>
    Object.values(await chrome.storage.session.get(null)).some(v => v?.active === id), kept), 'latest navigation')
  await unblocked(chat)
  if (process.env.SF_EXTENDED) {
    const prior = Object.values((await readLedger()).sessions[0].holders)[0]
    await until(async () => Object.values((await readLedger()).sessions[0].holders)[0] > prior,
                'visible browser heartbeat', 35000)
    const away = await context.newPage()
    await away.goto('https://example.invalid/idle')
    await delay(33000)
    await chat.bringToFront()
    await chat.reload()
    await unblocked(chat)
    assert.equal(sessions()[0].id, kept)
    await away.close()
    console.log('ok · visible heartbeat and MV3 idle interval')
  }
  console.log('ok · application toggle and rapid route changes')
  await chat.goto('https://example.invalid/done')
  await until(() => sessions().length === 0, 'leave site')
  for (const client of withSafari ? ['Safari', 'Guard'] : []) {
    const desktop = client === 'Guard'
    const fixture = join(root, desktop ? 'bin/guard/tests' : 'bin/safari/tests')
    const fixtureEnv = { ...env, [desktop ? 'SF_GUARD_FIXTURE' : 'SF_FIXTURE']: '1' }
    if (desktop) cli('activity', 'on')
    const helper = spawn(fixture, ['hold'], { env: fixtureEnv, stdio: 'pipe' })
    try {
      const [result] = await once(helper.stdout, 'data', { signal: AbortSignal.timeout(6000) })
      assert.equal(result.toString().trim(), 'allowed')
      const id = sessions()[0].id
      // The focus dialog correctly makes the underlying page inert. Create
      // the unsent draft before the same-document switch, as a user would.
      await chat.goto(base + '/settings')
      await chat.getByLabel('Draft').fill('PRIVATE_UNSENT_DRAFT')
      await chat.getByText('Existing conversation').click()
      await expectText(chat, 'in flight')
      assert.equal(await chat.getByLabel('Draft').inputValue(), 'PRIVATE_UNSENT_DRAFT')
      assert.equal(sessions()[0].id, id)
      assert.equal(sessions().length, 1)
      if (desktop) {
        const [attempt] = JSON.parse(cli('activity', '--json'))
        assert.equal(attempt.action, 'chat')
        assert.equal(attempt.active, 'OpenCode for Mac')
        assert.equal(attempt.target, 'ChatGPT')
      }
      await assertPrivate(worker)
    } finally {
      const exit = once(helper, 'exit', { signal: AbortSignal.timeout(6000) })
      helper.stdin.end('\n')
      assert.equal((await exit)[0], 0)
    }
    await activate(chat, 'Check again')
    await until(() => sessions().length === 1, 'Chrome acquires after ' + client + ' leaves')
    await unblocked(chat)
    assert.equal(await chat.getByLabel('Draft').inputValue(), 'PRIVATE_UNSENT_DRAFT')
    execFileSync(fixture, ['blocked'], { env: fixtureEnv, timeout: 6000 })
    assert.equal(sessions().length, 1)
    if (desktop) {
      const [attempt] = JSON.parse(cli('activity', '--json'))
      assert.equal(attempt.action, 'window')
      assert.equal(attempt.active, 'ChatGPT')
      assert.equal(attempt.target, 'Claude for Mac')
      await assertPrivate(worker)
      cli('activity', 'off')
    }
    await chat.goto('https://example.invalid/done')
    await until(() => sessions().length === 0, 'Chrome and ' + client + ' released')
    console.log('ok · live Chromium ↔ ' + client + ' fixture with the same local coordinator')
  }
  cli('uninstall')
  await chat.goto(base + '/c/new-thread-secret')
  await expectText(chat, 'unguarded')
  await chat.getByLabel('Draft').fill('PRIVATE_UNSENT_DRAFT')
  assert.equal(await chat.getByLabel('Draft').inputValue(), 'PRIVATE_UNSENT_DRAFT')
  await screenshot(chat, 'offline')
  cli('init', '--browser', 'chrome-for-testing')
  cli('enable')
  await activate(chat,'Retry')
  await until(() => sessions().length === 1, 'reconnect the same draft')
  await unblocked(chat)
  assert.equal(await chat.getByLabel('Draft').inputValue(), 'PRIVATE_UNSENT_DRAFT')
  await assertPrivate(worker)
  assert.deepEqual(issues, [])
  console.log('ok · site exit, unavailable coordinator and draft-preserving retry')
} finally {
  if (agent) agent.stdin.end('\n')
  await context?.close()
  await rm(home,{ recursive:true,force:true })
}
