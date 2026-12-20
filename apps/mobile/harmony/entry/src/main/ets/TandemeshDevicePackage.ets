import { RNPackage, TurboModule, TurboModulesFactory } from '@rnoh/react-native-openharmony/ts';
import type { TurboModuleContext } from '@rnoh/react-native-openharmony/ts';
import { inputMethod } from '@kit.IMEKit';
import { deviceInfo } from '@kit.BasicServicesKit';

const NAME = 'TandemeshDevice';

interface DeviceInfo {
  model: string;
}

// What src/lib/device.ts names the phone after when it pairs: its market name
// ("HUAWEI Mate 60 Pro"), or the product model where that is empty.
class TandemeshDevice extends TurboModule {
  async setScreenAwake(enabled: boolean): Promise<void> {
    const appWindow = await this.ctx.rnInstance.getRNWindow();
    await appWindow.setWindowKeepScreenOn(enabled);
  }

  // WebView owns the input connection. Do not attach a second editor here.
  async showTerminalKeyboard(): Promise<void> {
    await inputMethod.getController().showTextInput();
  }

  async info(): Promise<DeviceInfo> {
    return { model: deviceInfo.marketName || deviceInfo.productModel };
  }
}

class Factory extends TurboModulesFactory {
  createTurboModule(name: string): TurboModule | null {
    return name === NAME ? new TandemeshDevice(this.ctx) : null;
  }

  hasTurboModule(name: string): boolean {
    return name === NAME;
  }
}

export class TandemeshDevicePackage extends RNPackage {
  createTurboModulesFactory(ctx: TurboModuleContext): TurboModulesFactory {
    return new Factory(ctx);
  }
}
