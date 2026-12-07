module.exports = {
  root: true,
  extends: '@react-native',
  // ArkTS native modules and RNOH codegen are linted by harmony/codelinter.json.
  ignorePatterns: ['harmony/'],
  rules: {
    // `void promise` marks fire-and-forget calls in effects and handlers.
    'no-void': 'off',
  },
};
