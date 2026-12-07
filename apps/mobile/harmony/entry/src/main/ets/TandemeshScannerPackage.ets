import { RNPackage, TurboModule, TurboModulesFactory } from '@rnoh/react-native-openharmony/ts';
import type { TurboModuleContext } from '@rnoh/react-native-openharmony/ts';
import { scanBarcode, scanCore } from '@kit.ScanKit';
import { BusinessError } from '@kit.BasicServicesKit';

const NAME = 'TandemeshScanner';
// Scan Kit reports a user cancel as an error; the screen treats it as "no code".
const CANCELED = 1000500002;

// react-native-camera-kit has no HarmonyOS port, so the pairing screen uses the
// system scanner instead. It runs in its own UI and needs no camera permission.
class TandemeshScanner extends TurboModule {
  async scan(): Promise<string> {
    try {
      const result = await scanBarcode.startScanForResult(this.ctx.uiAbilityContext, {
        scanTypes: [scanCore.ScanType.QR_CODE],
        enableMultiMode: false,
        enableAlbum: true,
      });
      return result.originalValue;
    } catch (e) {
      if ((e as BusinessError).code === CANCELED) {
        return '';
      }
      throw new Error((e as BusinessError).message ?? 'scan failed');
    }
  }
}

class Factory extends TurboModulesFactory {
  createTurboModule(name: string): TurboModule | null {
    return name === NAME ? new TandemeshScanner(this.ctx) : null;
  }

  hasTurboModule(name: string): boolean {
    return name === NAME;
  }
}

export class TandemeshScannerPackage extends RNPackage {
  createTurboModulesFactory(ctx: TurboModuleContext): TurboModulesFactory {
    return new Factory(ctx);
  }
}
