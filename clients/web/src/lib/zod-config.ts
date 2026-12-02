import { config, z } from 'zod'

// Zod 4 compiles object schemas with `new Function` for speed, and probes for
// it with `Function('')` as soon as an object schema is built. The CSP has no
// 'unsafe-eval', so that probe is a violation on every page. Use Zod's
// interpreter instead. Every module must import `z` from here, never from
// 'zod' (ESLint enforces it): ES module order then guarantees this runs before
// any schema is built, whatever chunk the bundler puts the schema in.
config({ jitless: true })

export { z }
