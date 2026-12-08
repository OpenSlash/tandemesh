import { useEffect, useMemo, useRef, useState } from 'react'
import { AccessibilityInfo, Animated, Easing, StyleSheet, View } from 'react-native'
import Svg, { Path } from 'react-native-svg'
import { useTheme } from '../lib/theme'

// The fin from design/logo/kit (symbol, viewBox 256; it spans x 48-208, y 40-216),
// centred in a square of VIEW.size with room around it, so the cover reaches past every
// edge: the Svg clips at its viewBox, and a dot past it would show uncovered.
const FIN = 'M48 216 C66 152 120 84 188 40 C174 110 182 168 208 216 Z'
const VIEW = { x: 30, y: 30, size: 196 }
const CYCLE_MS = 1800
// Large dots on a square grid, a small one in the middle of each cell so the gaps do not
// read as empty; in viewBox units.
const SPACING = 12
const LARGE = 3.4
const SMALL = 1.5

type Point = [number, number]

function cubic(p0: Point, p1: Point, p2: Point, p3: Point, steps: number): Point[] {
  const out: Point[] = []
  for (let i = 1; i <= steps; i += 1) {
    const t = i / steps
    const u = 1 - t
    out.push([
      u * u * u * p0[0] + 3 * u * u * t * p1[0] + 3 * u * t * t * p2[0] + t * t * t * p3[0],
      u * u * u * p0[1] + 3 * u * u * t * p1[1] + 3 * u * t * t * p2[1] + t * t * t * p3[1],
    ])
  }
  return out
}

// The fin as a polygon, to leave out the dots the cover would hide anyway.
const OUTLINE: Point[] = [
  [48, 216],
  ...cubic([48, 216], [66, 152], [120, 84], [188, 40], 24),
  ...cubic([188, 40], [174, 110], [182, 168], [208, 216], 24),
]

function inside([x, y]: Point): boolean {
  let hit = false
  for (let i = 0, j = OUTLINE.length - 1; i < OUTLINE.length; j = i, i += 1) {
    const [xi, yi] = OUTLINE[i]
    const [xj, yj] = OUTLINE[j]
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) hit = !hit
  }
  return hit
}

// Whether any part of a dot of radius r can show inside the fin.
function shows(x: number, y: number, r: number): boolean {
  if (inside([x, y])) return true
  for (let i = 0; i < 8; i += 1) {
    const angle = (i * Math.PI) / 4
    if (inside([x + Math.cos(angle) * r, y + Math.sin(angle) * r])) return true
  }
  return false
}

// The dot field fills the square; only the dots that can show through the fin are kept.
// Phase runs from the square's lower left towards its upper right, the way the fin rises.
const DOTS = (() => {
  const reach = (x: number, y: number) => x - VIEW.x + (VIEW.y + VIEW.size - y) * 0.6
  const max = reach(VIEW.x + VIEW.size, VIEW.y)
  const dots: { x: number; y: number; large: boolean; phase: number }[] = []
  for (let y = VIEW.y + SPACING / 2; y < VIEW.y + VIEW.size + SPACING; y += SPACING) {
    for (let x = VIEW.x + SPACING / 2; x < VIEW.x + VIEW.size + SPACING; x += SPACING) {
      // The large dot grows to 1.1 times its size; the small one sits in the cell's middle.
      if (shows(x, y, LARGE * 1.1)) dots.push({ x, y, large: true, phase: reach(x, y) / max })
      const sx = x + SPACING / 2
      const sy = y + SPACING / 2
      if (shows(sx, sy, SMALL)) dots.push({ x: sx, y: sy, large: false, phase: reach(sx, sy) / max })
    }
  }
  return dots
})()

// The square with the fin cut out of it (even-odd), laid over the dots.
const COVER = `M${VIEW.x} ${VIEW.y}h${VIEW.size}v${VIEW.size}h${-VIEW.size}Z${FIN}`

// One wave crest passing a dot at `phase` as the loop runs 0..1: sampled, since
// interpolate is piecewise linear.
const SAMPLES = 24
function crest(phase: number, low: number, high: number) {
  const inputRange: number[] = []
  const outputRange: number[] = []
  for (let i = 0; i <= SAMPLES; i += 1) {
    const t = i / SAMPLES
    inputRange.push(t)
    const wave = (Math.cos(2 * Math.PI * (t - phase * 0.8)) + 1) / 2
    outputRange.push(low + (high - low) * wave ** 2)
  }
  return { inputRange, outputRange }
}

/**
 * The blocking loader: a field of dots rolling in a wave, seen through the fin. The cover
 * around the fin is painted in `backdrop`, so it must sit on that colour. Still when the
 * system asks for reduced motion.
 */
export function BrandLoader({ size = 84, backdrop }: { size?: number; backdrop?: string }) {
  const { colors } = useTheme()
  const cycle = useRef(new Animated.Value(0)).current
  const [still, setStill] = useState(false)

  useEffect(() => {
    let cancelled = false
    void AccessibilityInfo.isReduceMotionEnabled().then((reduce) => {
      if (!cancelled) setStill(reduce)
    })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    if (still) return
    // Native driver: the wave runs off the JS thread, so it stays smooth while the app works.
    const loop = Animated.loop(
      Animated.timing(cycle, { toValue: 1, duration: CYCLE_MS, easing: Easing.linear, useNativeDriver: true }),
    )
    loop.start()
    return () => loop.stop()
  }, [cycle, still])

  const waves = useMemo(
    () =>
      DOTS.map(({ phase, large }) =>
        large
          ? { opacity: cycle.interpolate(crest(phase, 0.25, 1)), transform: [{ scale: cycle.interpolate(crest(phase, 0.7, 1.1)) }] }
          : { opacity: cycle.interpolate(crest(phase, 0.2, 0.7)) },
      ),
    [cycle],
  )

  const scale = size / VIEW.size
  return (
    <View style={[styles.box, { width: size, height: size }]} accessibilityRole="progressbar">
      {DOTS.map(({ x, y, large }, index) => {
        const diameter = (large ? LARGE : SMALL) * 2 * scale
        return (
          <Animated.View
            key={`${x}:${y}`}
            style={[
              styles.dot,
              {
                width: diameter,
                height: diameter,
                borderRadius: diameter / 2,
                left: (x - VIEW.x) * scale - diameter / 2,
                top: (y - VIEW.y) * scale - diameter / 2,
                backgroundColor: colors.muted,
              },
              still ? styles.still : waves[index],
            ]}
          />
        )
      })}
      <Svg style={StyleSheet.absoluteFill} viewBox={`${VIEW.x} ${VIEW.y} ${VIEW.size} ${VIEW.size}`}>
        <Path d={COVER} fill={backdrop ?? colors.bg} fillRule="evenodd" />
        <Path d={FIN} fill="none" stroke={colors.line2} strokeWidth={2} />
      </Svg>
    </View>
  )
}

const styles = StyleSheet.create({
  // Nothing past the square, where the cover ends.
  box: { overflow: 'hidden' },
  dot: { position: 'absolute' },
  still: { opacity: 0.5 },
})
