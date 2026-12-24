const { getDefaultConfig, mergeConfig } = require('@react-native/metro-config');
const withStyles = require('./metro.nativewind');

/**
 * Metro configuration for Android and iOS.
 * HarmonyOS uses metro.harmony.config.js instead.
 *
 * @type {import('@react-native/metro-config').MetroConfig}
 */
const config = {};

module.exports = withStyles(mergeConfig(getDefaultConfig(__dirname), config));
