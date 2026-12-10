import { api, ApiError } from '../../api/client';
import { ROUTES, type Principal } from '../../api/types';
import { brandMark } from '../kit/brand';
import { el, q, setText } from '../kit/dom';
import { icon } from '../kit/icons';
import { formatKeys } from '../kit/commands';

export interface AuthState { needs_setup: boolean; user: Principal | null }

export function startScreen(host: HTMLElement, state: AuthState | null, version: string): Promise<Principal> {
  const setup = !!state?.needs_setup;
  const down = state === null;
  const node = el(`<section class="fs-start" aria-labelledby="fs-start-name">
  <div class="fs-start-center">
    <span class="fs-start-mark">${brandMark(56)}</span>
    <h1 class="fs-start-brand" id="fs-start-name">FormSocial <span class="fs-start-by">by nodemode.ai</span></h1>
    <p class="fs-start-sub">Social posts for your own accounts: write, review, voice and publish.</p>
    <p class="fs-start-version fs-mono"></p>
    <form class="fs-start-form" novalidate>
      <label class="fs-start-field"><span>User name</span><input class="fs-start-input" name="name" autocomplete="username" spellcheck="false" required></label>
      <label class="fs-start-field" data-display hidden><span>Your name</span><input class="fs-start-input" name="display" autocomplete="name" spellcheck="false"></label>
      <label class="fs-start-field"><span>Password</span><input class="fs-start-input" name="password" type="password" required minlength="10"></label>
      <p class="fs-start-error" role="alert" aria-live="assertive"></p>
      <div class="fs-start-actions">
        <button class="fs-start-action is-primary" type="submit"><span class="fs-start-label"></span><span class="fs-start-key">${formatKeys('Enter')}</span></button>
      </div>
    </form>
    <p class="fs-start-hint">${icon('info', 12)}<span class="fs-start-hint-text"></span></p>
  </div>
</section>`);
  const form = q<HTMLFormElement>(node, 'form');
  const name = q<HTMLInputElement>(node, 'input[name="name"]');
  const display = q<HTMLInputElement>(node, 'input[name="display"]');
  const password = q<HTMLInputElement>(node, 'input[name="password"]');
  const error = q(node, '.fs-start-error');
  const submit = q<HTMLButtonElement>(node, 'button[type="submit"]');
  setText(q(node, '.fs-start-version'), version ? `Version ${version}` : '');
  setText(q(node, '.fs-start-label'), setup ? 'Create the owner' : 'Sign in');
  password.autocomplete = setup ? 'new-password' : 'current-password';
  q(node, '[data-display]').hidden = !setup;
  setText(q(node, '.fs-start-hint-text'), down
    ? 'FormSocial could not reach its server. Start it with ./formsocial, then reload this page.'
    : setup
      ? 'Nobody has signed in to this server yet. The first person to sign in creates the owner account.'
      : 'Ask the owner of this server if you do not have an account yet.');
  if (down) { submit.disabled = true; name.disabled = true; password.disabled = true; }
  host.append(node);
  if (!down) name.focus();

  return new Promise<Principal>((resolve) => {
    form.addEventListener('submit', (ev) => {
      ev.preventDefault();
      if (submit.disabled) return;
      if (!name.value.trim()) { setText(error, 'Type your user name.'); name.focus(); return; }
      if (password.value.length < (setup ? 10 : 1)) { setText(error, setup ? 'The password needs at least 10 characters.' : 'Type your password.'); password.focus(); return; }
      submit.disabled = true;
      setText(error, '');
      const body: Record<string, string> = { name: name.value.trim(), password: password.value };
      if (setup && display.value.trim()) body.display = display.value.trim();
      api.post<{ user: Principal }>(ROUTES.auth + (setup ? '/setup' : '/login'), body)
        .then((out) => { node.remove(); resolve(out.user); })
        .catch((err: unknown) => {
          const msg = err instanceof ApiError ? err.message : 'The server did not answer. Check that FormSocial is running, then try again.';
          setText(error, msg.charAt(0).toUpperCase() + msg.slice(1) + (/[.!?]$/.test(msg) ? '' : '.'));
          submit.disabled = false;
          password.select();
        });
    });
  });
}
