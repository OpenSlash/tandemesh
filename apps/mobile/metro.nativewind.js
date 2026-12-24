const { withNativeWind } = require('nativewind/metro');

/** Adds class names to a Metro configuration, for every platform. */
module.exports = (config) => {
  const resolveRequest = config.resolver.resolveRequest;
  // Imported and required, the portal would be bundled twice, and dialogs would
  // render into the copy that no PortalHost shows.
  config.resolver.resolveRequest = (context, name, platform) =>
    name === '@rn-primitives/portal'
      ? { type: 'sourceFile', filePath: require.resolve(name) }
      : (resolveRequest ?? context.resolveRequest)(context, name, platform);
  return withNativeWind(config, { input: './global.css', configPath: './tailwind.config.ts', inlineRem: 16, disableTypeScriptGeneration: true });
};
