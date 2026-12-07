#pragma once

#include "RNOH/ArkTSTurboModule.h"
#include "RNOH/Package.h"

namespace rnoh {

// JSI side of the ArkTS TandemeshScanner module (ets/TandemeshScannerPackage.ets).
class JSI_EXPORT TandemeshScanner : public ArkTSTurboModule {
  public:
    TandemeshScanner(const ArkTSTurboModule::Context ctx, const std::string name) : ArkTSTurboModule(ctx, name) {
        methodMap_ = {ARK_ASYNC_METHOD_METADATA(scan, 0)};
    }
};

class TandemeshScannerPackage : public Package {
    class Delegate : public TurboModuleFactoryDelegate {
      public:
        SharedTurboModule createTurboModule(Context ctx, const std::string &name) const override {
            return name == "TandemeshScanner" ? std::make_shared<TandemeshScanner>(ctx, name) : nullptr;
        }
    };

  public:
    TandemeshScannerPackage(Package::Context ctx) : Package(ctx) {}

    std::unique_ptr<TurboModuleFactoryDelegate> createTurboModuleFactoryDelegate() override {
        return std::make_unique<Delegate>();
    }
};

} // namespace rnoh
