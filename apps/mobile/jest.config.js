// NativeWind's Metro plugin sets this; its Tailwind preset makes web styles without it.
process.env.NATIVEWIND_OS = 'ios';

module.exports = {
  preset: 'react-native',
  // Native HAR dependencies ship their own Jest snapshots.
  modulePathIgnorePatterns: ['<rootDir>/harmony/(?:.*/)?oh_modules/'],
  // pnpm nests packages under node_modules/.pnpm, so that segment must not stop the transform.
  transformIgnorePatterns: [
    'node_modules/(?!(\\.pnpm|nativewind|@rn-primitives|@react-native-ohos|@assistant-ui|assistant-stream|assistant-cloud|nanoid|(jest-)?react-native|@react-native(-community)?|@react-native/js-polyfills)/)',
  ],
};
