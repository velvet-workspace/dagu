// SPDX-License-Identifier: GPL-3.0-or-later
import { describe, expect, it } from 'vitest';
import { parseDagDoc } from '../parse';
import { editDocument } from '../patch';

describe('editor model parse ownership', () => {
  const source =
    'steps:\n  - name: first\n    run: echo original\n---\nname: untouched\n';
  const edit = (text: string, run: string) =>
    editDocument(text, (doc) => {
      doc.setIn(['steps', 0, 'run'], run);
    });

  it('reuses only the exact source and preserves later documents', () => {
    expect(parseDagDoc(source).ok).toBe(true);
    const other = source.replace('echo original', 'echo other');
    const result = edit(other, 'echo changed');
    expect(result.ok && result.text).toBe(
      other.replace('echo other', 'echo changed')
    );
    expect(edit(source, 'echo original')).toMatchObject({
      ok: false,
      code: 'noop',
    });
  });

  it('never shares mutable tagged scalar values with the model', () => {
    const tagged =
      'steps:\n  - name: first\n    run: echo original\n    date: !!timestamp 2020-01-01\n';
    const model = parseDagDoc(tagged);
    expect(model.ok).toBe(true);
    const date = model.steps[0]?.value.date as Date;
    expect(date).toBeInstanceOf(Date);
    date.setUTCFullYear(2030);
    const result = edit(tagged, 'echo changed');
    expect(result.ok && result.text).toBe(
      tagged.replace('echo original', 'echo changed')
    );
  });

  it('does not retain an edited tree after mutation or an exception', () => {
    const model = parseDagDoc(source);
    const result = edit(source, 'echo changed');
    expect(result.ok && result.text).toBe(
      source.replace('echo original', 'echo changed')
    );
    expect(model.steps[0]?.value.run).toBe('echo original');
    expect(edit(source, 'echo original')).toMatchObject({
      ok: false,
      code: 'noop',
    });
    parseDagDoc(source);
    expect(
      editDocument(source, (doc) => {
        doc.setIn(['steps', 0, 'run'], 'echo bad');
        throw new Error('abort');
      })
    ).toMatchObject({ ok: false, code: 'invalidYaml' });
    expect(edit(source, 'echo original')).toMatchObject({
      ok: false,
      code: 'noop',
    });
  });
});
