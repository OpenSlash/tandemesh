// Inline the pinned browser builds only in the local terminal document. This
// avoids a CDN and avoids evaluating the browser runtime inside Hermes.
const fs = require('node:fs')
const path = require('node:path')

// Metro sees these scripts as strings. Target the WebView, not Hermes, and
// keep the browser builds standalone (no RN helpers or project plugins).
function browserScript(source) {
  return require('@babel/core').transformSync(source, {
    babelrc: false,
    configFile: false,
    sourceType: 'script',
    presets: [[require.resolve('@babel/preset-env'), { targets: { chrome: '74' }, modules: false }]],
    comments: false,
    compact: true,
  }).code
}

module.exports = ({ types }) => ({
  visitor: {
    StringLiteral(node, state) {
      if (!state.filename?.endsWith('terminalDocument.ts')) return
      const files = {
        '__XTERM_JS__': () => require.resolve('@xterm/xterm'),
        '__SEARCH_JS__': () => require.resolve('@xterm/addon-search'),
        '__FIT_JS__': () => require.resolve('@xterm/addon-fit'),
        '__XTERM_CSS__': () => path.join(path.dirname(require.resolve('@xterm/xterm')), '../css/xterm.css'),
      }
      const key = node.node.value
      if (!Object.prototype.hasOwnProperty.call(files, key)) return
      const file = fs.readFileSync(files[key](), 'utf8')
      const source = key === '__XTERM_CSS__' ? file : browserScript(file)
      node.replaceWith(types.stringLiteral(source.replace(/<\/script/gi, '<\\/script')))
    },
  },
})
