// No Vercel account or deployment required. The builder rewrites the module
// name, so give it an isolated working directory even when running locally.
const {build} = require('@vercel/go')
const {glob} = require('@vercel/build-utils')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')

async function verify() {
  const workPath = fs.mkdtempSync(path.join(os.tmpdir(), 'bot-builder-'))
  try {
    for (const item of ['api','cmd','entry','internal','go.mod','go.sum']) {
      fs.cpSync(item, path.join(workPath,item), {recursive:true})
    }
    const files = await glob('**',workPath)
    for (const file of fs.readdirSync('api').filter(x => x.endsWith('.go'))) {
      const entrypoint = 'api/'+file
      const {result} = await build({entrypoint,files,workPath,config:{maxDuration:60},meta:{}})
      if (!result.output.files.bootstrap) throw new Error(entrypoint)
      console.log(entrypoint, result.output.runtime, result.output.architecture,'bootstrap OK')
    }
  } finally {
    fs.rmSync(workPath,{recursive:true,force:true})
  }
}
verify().catch(e => {console.error(e.message); process.exitCode=1})
