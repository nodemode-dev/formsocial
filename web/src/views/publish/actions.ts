import type { Post } from '../../api/types';
import { sentence } from '../posts/shared';
import { act, handleOf, load, nameOfPlatform, type Plan, type PlanItem } from './data';
import { publishConfirm, type PublishItem } from './dialogs';
import type { Store } from './state';

const item = (s: Store, x: PlanItem, body: string): PublishItem => ({
  platform: x.connector?.name ?? nameOfPlatform(x.platform),
  handle: handleOf(x.account),
  text: body || x.label || '(no text)',
});

export async function publishOne(s: Store, x: PlanItem, body: string, dry: boolean): Promise<boolean> {
  const name = x.connector?.name ?? nameOfPlatform(x.platform);
  if (!dry && !(await publishConfirm().ask([item(s, x, body)], s.dryRun))) return false;
  try {
    await act.publishVariant(x.variant_id, dry);
    s.ctx.toast(dry || s.dryRun ? `Trying ${name} without posting. The result shows under History.` : `Publishing to ${name}. The result shows under History.`);
    return true;
  } catch (e) {
    s.ctx.toast(`${name} was not published. ${sentence(e)}`, 'error');
    return false;
  }
}

export async function publishAll(s: Store, postId: string, known?: { plan: Plan | null; post: Post | null }): Promise<boolean> {
  let plan = known?.plan ?? null;
  let post = known?.post ?? null;
  try {
    [plan, post] = await Promise.all([plan ? Promise.resolve(plan) : load.plan(postId), post?.variants ? Promise.resolve(post) : load.post(postId)]);
  } catch (e) { s.ctx.toast(`The post could not be read. ${sentence(e)}`, 'error'); return false; }
  if (plan.post_status !== 'approved' && plan.post_status !== 'scheduled') {
    s.ctx.toast('Only an approved or scheduled post can be published. Approve it first.', 'error');
    return false;
  }
  const bodies = new Map((post.variants ?? []).map((v) => [v.id, v.body]));
  const ready = plan.variants.filter((v) => v.status === 'ready');
  if (!ready.length) { s.ctx.toast('No text of this post is marked ready. Mark the texts that should go out as ready first.', 'error'); return false; }
  if (!(await publishConfirm().ask(ready.map((x) => item(s, x, bodies.get(x.variant_id) ?? '')), s.dryRun))) return false;
  try {
    const out = await act.publishPost(postId);
    const n = out.jobs.length;
    const skipped = out.skipped ?? [];
    s.ctx.toast(`${n} ${n === 1 ? 'text is' : 'texts are'} on the way${s.dryRun ? ' as a dry run' : ''}.${skipped.length ? ` Not sent: ${skipped.join(' ')}` : ''}`, skipped.length ? 'error' : 'info');
    return true;
  } catch (e) {
    s.ctx.toast(`Nothing was published. ${sentence(e)}`, 'error');
    return false;
  }
}
