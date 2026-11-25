import { config } from 'zod'

// Zod 4 compiles object schemas with `new Function` for speed. The CSP has no
// 'unsafe-eval', so that would be blocked, and every parse would report a
// violation. Use Zod's interpreter instead. This must run before any schema is
// parsed, so main.tsx imports this module first.
config({ jitless: true })
