import './settings.css';
import type { ViewContext } from '../../ui/frame/api';
import { accountsSection } from './accounts';
import { agentsSection } from './agents';
import { elevenLabsSection } from './elevenlabs';
import { peopleSection } from './people';
import { publishingSection } from './publishing';

export function registerSettings(ctx: ViewContext): void {
  ctx.registerPrefsSection(elevenLabsSection(ctx));
  ctx.registerPrefsSection(accountsSection(ctx));
  ctx.registerPrefsSection(publishingSection(ctx));
  ctx.registerPrefsSection(agentsSection(ctx));
  ctx.registerPrefsSection(peopleSection(ctx));
}
