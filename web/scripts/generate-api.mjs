import { writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import openapiTS, { astToString } from 'openapi-typescript'

// One typed client per service: the candidate API and the admin API each have
// their own committed spec and generated schema.
const targets = [
  { spec: '../../openapi.yaml', out: '../src/lib/api-schema.gen.ts' },
  {
    spec: '../../openapi-admin.yaml',
    out: '../src/lib/admin-schema.gen.ts',
  },
]

for (const target of targets) {
  const ast = await openapiTS(new URL(target.spec, import.meta.url))

  writeFileSync(
    fileURLToPath(new URL(target.out, import.meta.url)),
    astToString(ast),
  )
}
