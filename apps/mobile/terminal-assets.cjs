// Inline the pinned browser builds only in the local terminal document. This
// avoids a CDN and avoids evaluating the browser runtime inside Hermes.
const fs = require('node:fs')
const path = require('node:path')
module.exports = ({ types }) => ({
  visitor: {
    StringLiteral(node, state) {
      if (!state.filename?.endsWith('terminalDocument.ts')) return
      const files = {
        '__XTERM_JS__': () => require.resolve('@xterm/xterm'),
        '__FIT_JS__': () => require.resolve('@xterm/addon-fit'),
        '__XTERM_CSS__': () => path.join(path.dirname(require.resolve('@xterm/xterm')), '../css/xterm.css'),
      }
      const key = node.node.value
      if (!Object.prototype.hasOwnProperty.call(files, key)) return
      const source = fs.readFileSync(files[key](), 'utf8')
      node.replaceWith(types.stringLiteral(source.replace(/<\/script/gi, '<\\/script')))
    },
  },
})
