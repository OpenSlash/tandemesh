import { Brain, Cpu, ShieldCheck, SlidersHorizontal, Users, Zap, type LucideIcon } from 'lucide-react'
import type { ACPSetting } from '../lib/acpSettings'

/**
 * The icon a session setting shows in the composer toolbar: by ACP category,
 * else by what common agents call their own settings, else a generic one.
 */
export function acpIcon(setting: ACPSetting): LucideIcon {
  switch (setting.category ?? (setting.kind === 'mode' ? 'mode' : '')) {
    case 'thought_level':
      return Brain
    case 'mode':
      return ShieldCheck
    case 'model':
      return Cpu
  }
  const words = `${setting.id} ${setting.name ?? ''}`.toLowerCase()
  if (words.includes('fast')) return Zap
  if (words.includes('collab')) return Users
  return SlidersHorizontal
}
