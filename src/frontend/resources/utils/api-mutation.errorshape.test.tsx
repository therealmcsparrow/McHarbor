// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { act, render, screen } from '@testing-library/react';
import { Toaster, toast } from 'sonner';
import { afterEach, describe, expect, it } from 'vitest';
import { publishToastBridge } from '@core/plugins/toastBridge';
import { useErrorDetails } from '@resources/stores/errorDetails';
import {
  ACCEPTED_ENVELOPE_VERSIONS,
  ApiError,
  apiErrorOf,
  assertSuccess,
  errorDetailsOf,
} from '@resources/utils/api-mutation';
import { contractAccepts, envelopeCases } from '../../test/errorEnvelopeCases';

const cases = envelopeCases();

describe('error envelope contract: frontend error path', () => {
  it('reads every sample of the contract', () => {
    expect(cases.length).toBeGreaterThanOrEqual(6);
  });

  it('states the same accepted versions as the contract', () => {
    expect([...ACCEPTED_ENVELOPE_VERSIONS]).toEqual(contractAccepts());
  });

  it.each(cases)('assertSuccess throws an ApiError carrying every field: $name', (c) => {
    let thrown: unknown;
    try {
      assertSuccess(c.envelope);
    } catch (err) {
      thrown = err;
    }
    expect(thrown).toBeInstanceOf(ApiError);
    const details = (thrown as ApiError).details;
    expect(details.summary).toContain(c.error);
    expect(details.code).toBe(c.code);
    expect(details.detail).toBe(c.detail === '' ? undefined : c.detail);
    expect(details.requestId).toBe(c.request_id === '' ? undefined : c.request_id);
    expect((thrown as ApiError).errorId).toBe(c.request_id === '' ? undefined : c.request_id);
  });

  it.each(cases)('apiErrorOf and errorDetailsOf agree, and never print "undefined": $name', (c) => {
    const err = apiErrorOf(c.envelope, c.status);
    expect(err.status).toBe(c.status);
    expect(errorDetailsOf(err, 'op')).toMatchObject({ operation: 'op', code: c.code });
    expect(err.message).not.toContain('undefined');
    if (c.detail) expect(err.message).toContain(c.detail);
  });

  it('errorDetailsOf reads details off a plugin-bundle ApiError by shape, not by class', () => {
    const c = cases[0]!;
    const foreign = Object.assign(new Error('x'), { details: { summary: 's', detail: c.detail, at: 'now' } });
    expect(errorDetailsOf(foreign).detail).toBe(c.detail);
  });
});

describe('error envelope contract: plugin toast (hostToast.error)', () => {
  afterEach(() =>
    act(() => {
      useErrorDetails.getState().close();
      toast.dismiss();
    }),
  );

  it.each(cases)('shows the failure, and the cause only when there is one: $name', async (c) => {
    publishToastBridge();
    render(<Toaster />);
    act(() => {
      window.McharborHost!.toast!.error(
        'Remove volume',
        errorDetailsOf(apiErrorOf(c.envelope, c.status), 'Remove volume'),
      );
    });
    expect(await screen.findByText('Remove volume')).toBeInTheDocument();
    expect(document.body.textContent).not.toContain('undefined');
    if (c.detail) expect(document.body.textContent).toContain(c.detail);
  });
});
