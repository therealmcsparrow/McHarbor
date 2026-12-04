// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { cva, type VariantProps } from 'class-variance-authority';
import { useTranslation } from 'react-i18next';
import { cn } from '@resources/utils/cn';

const spinnerVariants = cva('block animate-spin rounded-full border-primary border-t-transparent', {
  variants: {
    size: {
      sm: 'h-4 w-4 border-2',
      md: 'h-5 w-5 border-2',
      lg: 'h-6 w-6 border-2',
      xl: 'h-8 w-8 border-4',
    },
  },
  defaultVariants: {
    size: 'md',
  },
});

type SpinnerProps = {
  className?: string;
  /** Accessible name announced to assistive tech; defaults to the translated "Loading...". */
  label?: string;
  /** Hides the spinner from assistive tech when the parent already announces the loading state. */
  decorative?: boolean;
} & VariantProps<typeof spinnerVariants>;

export function Spinner({ size, className, label, decorative = false }: SpinnerProps) {
  const { t } = useTranslation('common');
  const classes = cn(spinnerVariants({ size, className }));
  if (decorative) return <div aria-hidden="true" className={classes} />;
  return <output aria-label={label ?? t('common.loading')} className={classes} />;
}
