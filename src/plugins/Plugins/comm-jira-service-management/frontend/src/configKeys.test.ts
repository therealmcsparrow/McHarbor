// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { describe, expect, it } from 'vitest';
import de from '../../i18n/de/common.json';
import en from '../../i18n/en/common.json';
import es from '../../i18n/es/common.json';
import fr from '../../i18n/fr/common.json';
import nl from '../../i18n/nl/common.json';
import pt from '../../i18n/pt/common.json';
import { CONFIG_FIELD_KEYS } from './fieldDecls';

type Bundle = { config: Record<string, { label?: string; help?: string }> };
const LOCALES: Record<string, Bundle> = { en, nl, de, es, fr, pt };

describe('ConfigForm i18n keys', () => {
  it('lists every field the form renders', () => {
    expect(CONFIG_FIELD_KEYS).toContain('name');
    expect(CONFIG_FIELD_KEYS.length).toBeGreaterThan(15);
  });

  it.each(Object.keys(LOCALES))('%s carries a label and a help line for every field', (locale) => {
    const config = LOCALES[locale]?.config ?? {};
    for (const key of CONFIG_FIELD_KEYS) {
      expect(config[key]?.label, `${locale} config.${key}.label`).toBeTruthy();
      expect(config[key]?.help, `${locale} config.${key}.help`).toBeTruthy();
    }
  });
});
