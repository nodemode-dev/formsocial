import type { Account } from '../../api/types';
import type { ViewContext } from '../../ui/frame/api';
import { sentence } from '../posts/shared';
import { load, type Connector, type LinkStatus, type Publication } from './data';

type Fn = () => void;

export class Store {
  connectors = new Map<string, Connector>();
  accounts: Account[] = [];
  credSet: Record<string, boolean> = {};
  reported = new Map<string, string>();
  links: LinkStatus | null = null;
  dryRun = false;
  pubs = new Map<string, Publication>();
  accountsError = '';
  connectorsError = '';
  private subs = new Map<string, Set<Fn>>();

  constructor(readonly ctx: ViewContext) {}

  get owner(): boolean { return this.ctx.user.role === 'owner'; }

  on(topic: 'accounts' | 'pubs' | 'settings', fn: Fn): void {
    let s = this.subs.get(topic);
    if (!s) { s = new Set(); this.subs.set(topic, s); }
    s.add(fn);
  }

  emit(topic: 'accounts' | 'pubs' | 'settings'): void { for (const fn of this.subs.get(topic) ?? []) fn(); }

  account(id: string): Account | undefined { return this.accounts.find((a) => a.id === id); }

  async loadAccounts(): Promise<void> {
    const [c, a, l] = await Promise.allSettled([load.connectors(), load.accounts(), load.links()]);
    if (c.status === 'fulfilled') { this.connectors = new Map(c.value.map((x) => [x.platform, x])); this.connectorsError = ''; }
    else this.connectorsError = `The list of platforms FormSocial can post to did not load. ${sentence(c.reason)}`;
    if (a.status === 'fulfilled') { this.accounts = a.value.accounts; this.credSet = a.value.credential_set ?? {}; this.accountsError = ''; }
    else this.accountsError = `The accounts did not load. ${sentence(a.reason)}`;
    this.links = l.status === 'fulfilled' ? l.value : null;
    this.emit('accounts');
  }

  async loadSettings(): Promise<void> {
    try {
      const v = await load.settings();
      this.dryRun = v['publish.dry_run'] === 'on';
    } catch { this.dryRun = false; }
    this.emit('settings');
  }

  putAccount(a: Account, credSet?: boolean): void {
    const i = this.accounts.findIndex((x) => x.id === a.id);
    if (i >= 0) this.accounts[i] = a; else this.accounts.push(a);
    if (credSet !== undefined) this.credSet[a.id] = credSet;
    this.emit('accounts');
  }

  dropAccount(id: string): void {
    this.accounts = this.accounts.filter((a) => a.id !== id);
    delete this.credSet[id];
    this.emit('accounts');
  }

  putPub(p: Publication): void {
    this.pubs.set(p.id, p);
    this.emit('pubs');
  }

  putPubs(list: Publication[]): void {
    for (const p of list) this.pubs.set(p.id, p);
    this.emit('pubs');
  }
}
