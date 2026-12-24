/*
 * Copyright (c) 2025 Huawei Device Co., Ltd. All rights reserved
 * Use of this source code is governed by a MIT license that can be
 * found in the LICENSE file.
 */


import type {RNPackageContext, RNPackage} from '@rnoh/react-native-openharmony/ts';
import { AsyncStoragePackage } from '@react-native-ohos/async-storage';
import { WebViewPackage } from '@react-native-ohos/react-native-webview/ts';
import { SvgPackage } from '@react-native-ohos/react-native-svg';
import { RNSecureKeyStorePackage } from '@react-native-ohos/react-native-secure-key-store';
import { ReanimatedWorkletPackage } from '@react-native-ohos/react-native-worklets/ts';
import { ReanimatedPackage } from '@react-native-ohos/react-native-reanimated/ts';
import { TandemeshScannerPackage } from './TandemeshScannerPackage';
import { TandemeshDevicePackage } from './TandemeshDevicePackage';

export function createRNPackages(ctx: RNPackageContext): RNPackage[] {
  return [new AsyncStoragePackage(ctx), new SvgPackage(ctx), new WebViewPackage(ctx), new ReanimatedWorkletPackage(ctx), new ReanimatedPackage(ctx), new RNSecureKeyStorePackage(ctx), new TandemeshScannerPackage(ctx), new TandemeshDevicePackage(ctx)];
}
