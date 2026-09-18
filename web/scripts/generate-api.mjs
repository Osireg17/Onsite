import { writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import openapiTS, { astToString } from 'openapi-typescript'
import ts from 'typescript'

const spec = new URL('../../openapi.yaml', import.meta.url)
const out = fileURLToPath(
  new URL('../src/lib/api-schema.gen.ts', import.meta.url),
)

const ast = await openapiTS(spec, {
  transform(schemaObject) {
    if (schemaObject.format === 'uuid') {
      return ts.factory.createTypeReferenceNode('UUID')
    }
  },
})

const header = "import type { UUID } from './types'\n\n"

writeFileSync(out, header + astToString(ast))
