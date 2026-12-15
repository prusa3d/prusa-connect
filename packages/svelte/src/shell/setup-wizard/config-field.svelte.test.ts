// A key the operator's file sets is shown and not editable (ADR-20261015-ejz
// rule 12). A text key is disabled like a switch or a list, so it does not
// look like a field that takes typing.
import { describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import type { SetupKey } from '../../data';
import ConfigField from './config-field.svelte';
import { addWizardTexts } from './texts';

addWizardTexts();

const title = (locked: boolean): SetupKey => ({
  path: 'core.frontend.title',
  group: 'frontend',
  level: 'basic',
  kind: 'text',
  default: 'Prusa Connect',
  choices: [],
  doc: '',
  secret: false,
  locked,
  reference: 'config/#key-core.frontend.title',
});

const fieldOf = async (locked: boolean) => {
  await render(ConfigField, {
    props: {
      key: title(locked),
      shown: 'Prusa Connect',
      answered: false,
      file: '/srv/config/config.yaml',
      docsHref: undefined,
      showError: false,
      onanswer: vi.fn(),
      onforget: vi.fn(),
    },
  });

  return page.getByRole('textbox');
};

describe('a text key', () => {
  it('is disabled when the operator file sets it', async () => {
    await expect.element(await fieldOf(true)).toBeDisabled();
  });

  it('is enabled when the operator file leaves it out', async () => {
    await expect.element(await fieldOf(false)).toBeEnabled();
  });
});
