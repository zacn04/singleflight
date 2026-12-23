import { copyFile, mkdir, readFile, writeFile } from 'node:fs/promises'
import { resolve } from 'node:path'

const dest = resolve('dist/extension')
await mkdir(resolve(dest, 'icons'), { recursive: true })
const manifest = JSON.parse(await readFile('extension/manifest.json', 'utf8'))
for (const path of Object.values(manifest.icons)) {
  await copyFile(resolve('extension', path), resolve(dest, path))
}
const read = file => readFile(resolve(dest, file), 'utf8')
for (const file of ['manifest.json', 'popup.html', 'idea.html', 'page.css']) {
  await copyFile(resolve('extension', file), resolve(dest, file))
}
// A classic worker, no runtime loader, dependencies, eval or remote code.
await writeFile(resolve(dest, 'worker.js'), (await read('routes.js')) + '\n' + (await read('worker.js')))
const css = await readFile('extension/screen.css', 'utf8')
await writeFile(resolve(dest, 'screen.js'), 'const screenCSS = ' + JSON.stringify(css) + ';\n' + (await read('screen.js')))
