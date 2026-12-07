#pragma once

#include "RNOH/Package.h"
#include "TandemeshTailnetModule.h"

namespace rnoh {

class TandemeshTailnetFactoryDelegate : public TurboModuleFactoryDelegate {
 public:
  SharedTurboModule createTurboModule(Context ctx, const std::string& name) const override {
    if (name == "TandemeshTailnet") {
      return std::make_shared<TandemeshTailnetModule>(ctx, name);
    }
    return nullptr;
  }
};

class TandemeshTailnetPackage : public Package {
 public:
  TandemeshTailnetPackage(Package::Context ctx) : Package(ctx) {}

  std::unique_ptr<TurboModuleFactoryDelegate> createTurboModuleFactoryDelegate() override {
    return std::make_unique<TandemeshTailnetFactoryDelegate>();
  }
};

} // namespace rnoh
