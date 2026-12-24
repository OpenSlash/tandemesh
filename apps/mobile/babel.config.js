// NativeWind drops style functions, which some screens still use for their pressed looks,
// so only the files that need class names get it. Reanimated renders some of those views.
const NATIVEWIND = /[\\/]src[\\/]components[\\/]ui[\\/]|[\\/]@rn-primitives[\\/]|react-native-reanimated[\\/]/;
const worklets = require.resolve('react-native-worklets/plugin');

module.exports = {
  plugins: [require.resolve('./terminal-assets.cjs')],
  overrides: [
    { exclude: NATIVEWIND, presets: ['module:@react-native/babel-preset'], plugins: [worklets] },
    {
      test: NATIVEWIND,
      presets: ['module:@react-native/babel-preset'],
      // What nativewind/babel adds; that preset names plugins which pnpm hides from it in Xcode's build.
      plugins: [
        require.resolve('react-native-css-interop/dist/babel-plugin'),
        [require.resolve('@babel/plugin-transform-react-jsx'), { runtime: 'automatic', importSource: 'nativewind' }],
        worklets,
      ],
    },
  ],
};
