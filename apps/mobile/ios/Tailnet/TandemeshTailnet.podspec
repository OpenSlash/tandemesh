# The embedded Tailscale node for iOS. Tailnet.xcframework is built from
# pkg/mobiletailnet with scripts/build-mobile-tailnet.sh and is not committed.
Pod::Spec.new do |s|
  s.name         = 'TandemeshTailnet'
  s.version      = '0.0.1'
  s.summary      = 'Embedded Tailscale node for Tandemesh Mobile'
  s.homepage     = 'https://github.com/OpenSlash/tandemesh'
  s.license      = { :type => 'Apache-2.0' }
  s.author       = 'Tandemesh'
  s.platform     = :ios, '15.1'
  s.source       = { :path => '.' }
  s.source_files = '*.{swift,m}'
  s.vendored_frameworks = 'Tailnet.xcframework'
  s.swift_version = '5.0'
  s.dependency 'React-Core'
end
