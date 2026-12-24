// assistant-ui's stream package subclasses TransformStream while it loads, and React Native
// engines have no web streams. Our messages come from the plane's socket, so none is ever opened.
const scope = globalThis as unknown as Record<string, unknown>
for (const name of ['ReadableStream', 'WritableStream', 'TransformStream']) {
  scope[name] ??= class {
    constructor() {
      throw new Error(`${name} is not available on this device`)
    }
  }
}
