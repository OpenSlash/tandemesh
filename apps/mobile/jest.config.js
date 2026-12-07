module.exports = {
  preset: 'react-native',
  // pnpm nests packages under node_modules/.pnpm, so that segment must not stop the transform.
  transformIgnorePatterns: [
    'node_modules/(?!(\\.pnpm|(jest-)?react-native|@react-native(-community)?|@react-native/js-polyfills)/)',
  ],
};
