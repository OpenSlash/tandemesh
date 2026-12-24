module.exports = {
  preset: 'react-native',
  // Native HAR dependencies ship their own Jest snapshots.
  modulePathIgnorePatterns: ['<rootDir>/harmony/(?:.*/)?oh_modules/'],
  // pnpm nests packages under node_modules/.pnpm, so that segment must not stop the transform.
  transformIgnorePatterns: [
    'node_modules/(?!(\\.pnpm|@assistant-ui|assistant-stream|assistant-cloud|nanoid|(jest-)?react-native|@react-native(-community)?|@react-native/js-polyfills)/)',
  ],
};
