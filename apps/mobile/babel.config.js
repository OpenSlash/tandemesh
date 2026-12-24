// Only our own code and what renders its class names; other packages keep React's own JSX.
// NativeWind drops `style` functions: write a pressed look as `active:` classes.
const NATIVEWIND = /[\\/]mobile[\\/]src[\\/]|[\\/]@rn-primitives[\\/]|react-native-reanimated[\\/]/;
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
