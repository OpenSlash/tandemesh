#pragma once

#include "RNOH/ArkTSTurboModule.h"
#include "RNOH/Package.h"

namespace rnoh {

// JSI side of the ArkTS TandemeshDevice module (ets/TandemeshDevicePackage.ets).
class JSI_EXPORT TandemeshDevice : public ArkTSTurboModule {
  public:
    TandemeshDevice(const ArkTSTurboModule::Context ctx, const std::string name) : ArkTSTurboModule(ctx, name) {
        methodMap_ = {
            ARK_ASYNC_METHOD_METADATA(info, 0),
            ARK_ASYNC_METHOD_METADATA(setScreenAwake, 1),
            ARK_ASYNC_METHOD_METADATA(showTerminalKeyboard, 0),
        };
    }
};

class TandemeshDevicePackage : public Package {
    class Delegate : public TurboModuleFactoryDelegate {
      public:
        SharedTurboModule createTurboModule(Context ctx, const std::string &name) const override {
            return name == "TandemeshDevice" ? std::make_shared<TandemeshDevice>(ctx, name) : nullptr;
        }
    };

  public:
    TandemeshDevicePackage(Package::Context ctx) : Package(ctx) {}

    std::unique_ptr<TurboModuleFactoryDelegate> createTurboModuleFactoryDelegate() override {
        return std::make_unique<Delegate>();
    }
};

} // namespace rnoh
