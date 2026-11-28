import './graph.css';
import type { ViewCommand } from '../../ui/frame/api';
import type { View } from '../registry';
import { liveRuns, Screen } from './screen';

let screen: Screen | null = null;
let route = '';

const onRecipe = (): boolean => !!route && route !== 'hooks';

const commands: ViewCommand[] = [
  { id: 'recipes-list', label: 'All Recipes', icon: 'graph', run: () => { location.hash = '#/graph'; } },
  { id: 'hooks-open', label: 'Webhooks...', icon: 'link', global: true, run: () => { location.hash = '#/graph/hooks'; } },
  { id: 'recipe-save', label: 'Save Recipe', icon: 'check', run: () => screen?.root.querySelector<HTMLButtonElement>('.fs-graph-page [data-act="save"]:not(:disabled)')?.click(), enabled: onRecipe },
  { id: 'recipe-run', label: 'Run Recipe Now...', icon: 'play', run: () => screen?.root.querySelector<HTMLButtonElement>('.fs-graph-page [data-act="run"]')?.click(), enabled: onRecipe },
  { id: 'recipe-add-step', label: 'Add Step', icon: 'plus', run: () => screen?.root.querySelector<HTMLButtonElement>('.fs-graph-page [data-act="add"]:not(:disabled)')?.click(), enabled: onRecipe },
];

export const view: View = {
  id: 'graph',
  title: 'Recipes',
  icon: 'graph',
  nav: { count: () => liveRuns() },
  commands,
  mount(root, ctx) {
    screen = new Screen(ctx);
    root.append(screen.root);
  },
  show(rest) {
    route = decodeURIComponent(rest.split('/')[0] ?? '');
    screen?.show(rest);
  },
  reload() { screen?.reload(); },
};
