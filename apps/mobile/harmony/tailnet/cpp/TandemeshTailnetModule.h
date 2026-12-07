#pragma once

#include "RNOH/TurboModule.h"

namespace rnoh {

// The embedded Tailscale node (pkg/mobiletailnet, built into
// libtandemesh_tailnet.so by scripts/build-ohos-tailnet.sh). Same methods as
// the iOS module: start, status, forward, stop, all returning promises.
class JSI_EXPORT TandemeshTailnetModule : public TurboModule {
 public:
  TandemeshTailnetModule(const TurboModule::Context ctx, const std::string name);

  std::shared_ptr<facebook::react::CallInvoker> invoker() const { return jsInvoker_; }
};

} // namespace rnoh
