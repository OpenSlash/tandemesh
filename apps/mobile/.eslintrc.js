module.exports = {
  root: true,
  extends: '@react-native',
  // ArkTS native modules and RNOH codegen are linted by harmony/codelinter.json.
  ignorePatterns: ['harmony/'],
  rules: {
    // `void promise` marks fire-and-forget calls in effects and handlers.
    'no-void': 'off',
    'no-restricted-syntax': ['error', {
      selector: "JSXAttribute[name.name='style'] > JSXExpressionContainer > ArrowFunctionExpression",
      message: 'NativeWind drops style functions; use `active:` classes for a pressed look.',
    }],
  },
};
