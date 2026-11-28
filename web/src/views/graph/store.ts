import type { Account } from '../../api/types';
import { hooksApi, otherApi, recipesApi, type Connector, type HookEvent, type HookIn, type HookOut, type Person, type StepKind, type TriggerKind } from './data';

export interface Catalog {
  kinds: StepKind[];
  triggers: TriggerKind[];
  connectors: Connector[];
  people: Person[];
  accounts: Account[];
  hooksOut: HookOut[];
  hooksIn: HookIn[];
  events: HookEvent[];
}

export const catalog: Catalog = { kinds: [], triggers: [], connectors: [], people: [], accounts: [], hooksOut: [], hooksIn: [], events: [] };

let loading: Promise<void> | null = null;
const listeners = new Set<() => void>();

export function onCatalog(fn: () => void): void { listeners.add(fn); }

export function loadCatalog(force = false): Promise<void> {
  if (loading && !force) return loading;
  loading = (async () => {
    const [k, t, c, p, a, ho, hi, ev] = await Promise.allSettled([recipesApi.kinds(), recipesApi.triggers(), otherApi.connectors(), otherApi.people(), otherApi.accounts(), hooksApi.outList(), hooksApi.inList(), hooksApi.events()]);
    if (k.status === 'fulfilled') catalog.kinds = k.value;
    if (t.status === 'fulfilled') catalog.triggers = t.value;
    if (c.status === 'fulfilled') catalog.connectors = c.value;
    if (p.status === 'fulfilled') catalog.people = p.value;
    if (a.status === 'fulfilled') catalog.accounts = a.value;
    if (ho.status === 'fulfilled') catalog.hooksOut = ho.value;
    if (hi.status === 'fulfilled') catalog.hooksIn = hi.value;
    if (ev.status === 'fulfilled') catalog.events = ev.value;
    for (const fn of listeners) fn();
  })();
  return loading;
}

export function setHooks(out: HookOut[] | null, inb: HookIn[] | null): void {
  if (out) catalog.hooksOut = out;
  if (inb) catalog.hooksIn = inb;
  for (const fn of listeners) fn();
}
